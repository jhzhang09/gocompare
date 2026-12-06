# Formal Invariants, Proof Sketches & Counterexamples

This document catalogs the implicit invariants across `gocompare`'s core packages, provides proof sketches for invariants that hold, and records every counterexample discovered during formal auditing (all reproduced in executable property/invariant tests and fixed in code).

---

## 1. `internal/textcompare` — Line Diffs, Algorithms, and Anchors

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Hunk Reconstruction**: Applying `Result.Hunks` to normalized `left` replaces `left[LeftStart:LeftEnd]` with `right[RightStart:RightEnd]` and yields `right` identically. | **Holds** | *Induction on segments*: Between consecutive anchors `(prevL, prevR)` and `(point.Left, point.Right)`, `myers`, `patience`, and `histogram` partition `[0, n) x [0, m)` into maximal common snakes and edit hunks. `coalesce` merges only overlapping/adjacent hunks while preserving exact slice endpoints (`LeftStart <= LeftEnd`, `RightStart <= RightEnd`, strictly non-decreasing). Offset translation `+ prevL, + prevR` preserves the partition across anchors. |
| **Anchor Monotonicity & Bounds**: `Compare` rejects any anchor sequence that is not component-wise non-decreasing or exceeds `[0, len(a)] x [0, len(b)]`. | **Holds** | Checked explicitly in `Compare` (`compare.go:69-72`): `point.Left < prevL || point.Right < prevR || point.Left > len(a) || point.Right > len(b)` returns an error before any partial result is returned. |
| **Hunk Non-Overlap**: For consecutive hunks `h[i], h[i+1]`, `h[i].LeftEnd <= h[i+1].LeftStart` and `h[i].RightEnd <= h[i+1].RightStart`. | **Holds** | Enforced by `coalesce` (`diff.go`), which merges any `h` with `h.LeftStart <= last.LeftEnd && h.RightStart <= last.RightEnd`. |
| **Trailing-Newline Folding**: `split("a\n")` and `split("a")` both return `[]string{"a"}`. | **Documented Caveat** | Intentional in `textcompare` (`compare.go:147-161`) for display diffing; `internal/merge` preserves trailing newlines explicitly via `splitLines` (`strings.SplitAfter`). |

---

## 2. `internal/merge` — Two-Way & Three-Way Merge

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **One-Sided & Identical-Edit Identity**: `MergeThree(B, X, B) == X`, `MergeThree(B, B, X) == X`, `MergeThree(B, X, X) == X` with `ConflictCount() == 0`. | **Holds** | When `right == base`, `rightHunks` is empty (`tookRight == false`), so every hunk from `leftHunks` emits `leftText`. Symmetric for `left == base`. When `left == right`, `leftHunks` and `rightHunks` are identical, so `equalLines(leftText, rightText)` holds on every region, emitting `leftText` with 0 conflicts. |
| **Three-Way Symmetry**: Conflicts of `MergeThree(B, L, R)` mirror `MergeThree(B, R, L)` with `Left`/`Right` swapped. | **Holds** | `absorb` and `endBase` expansion are symmetric in `leftHunks` and `rightHunks` (`merge.go:137-156`), and `equalLines` is symmetric. |
| **Alignment Fidelity & `Take` Immutability**: `Alignments()` preserves all original lines of `base`, `left`, `right` invariant under any sequence of `Take(idx, choice)` calls; `Take` strictly decrements `ConflictCount()` and never mutates the receiver `Result`. | **Holds** | `Take` clones `r.chunks` (`merge.go:335`), preserves `item.base`, `item.left`, `item.right`, and `item.aligned` on the resolved chunk, and decrements `next.conflicts`. |
| **Two-Way Trailing Newline**: `MergeTwo("a\nb", "a\nb\n")` conflicts and `Take(0, ChoiceLeft)` preserves `"a\nb"`. | **Holds** | `splitLines` retains `"\n"` on each line so `"b"` != `"b\n"`. |

---

## 3. `internal/operations` — Transactional Directory Sync, Pause/Resume & Restore

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Root Disjointness**: `Preview` rejects identical or nested `left`/`right` roots. | **Holds** | `plan.go:74-80` resolves symlinks on both roots and checks `nested(a, b) || nested(b, a)`. |
| **Topological Action Ordering**: `create-directory` precedes `copy` precedes `delete` precedes `remove-directory` (deepest-first). | **Holds** | `sort.SliceStable` with `rank` `{0,1,2,3}` and descending `/` depth for `remove-directory` (`plan.go:172-196`). |
| **Post-Sync Edit Protection**: `Restore` refuses to delete or overwrite any copied target file whose size or SHA-256 changed after sync. | **Holds** | `sameContent` (`restore.go:168,184-193`) verifies `fingerprint` size + SHA-256 against `action.SourceVersion` before unlinking or restoring backup. |
| **Paused Journal State Machine**: After `Restore` succeeds (`RolledBack == true`), `Resume` MUST NOT execute remaining actions on top of rolled-back state. | **Counterexample Fixed** | *Counterexample*: `ExecutePauseBefore(ctx, p, bak, 1)` → `Restore(ctx, journal)` left `report.Paused == true` and `report.Plan != nil`, allowing `Resume` to run actions `1..N` on top of undone action `0`. *Fix*: `Restore` clears `report.Paused = false` and `report.Plan = nil` when `undoErr == nil` (`restore.go:60-64`). |
| **Directory Mode Preservation**: `remove-directory` undone by `Restore` preserves original directory permissions. | **Counterexample Fixed** | `undoRecord` case `"remove-directory"` hardcoded `0o755`; fixed to use `action.TargetVersion.Mode & os.ModePerm` (fallback `0o755`). |

---

## 4. `internal/document` — Encoding, Optimistic Concurrency & Read-Only Guard

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Lossless Round-Trip**: For any file accepted by `ReadDetected`, `Save(ctx, f.Text)` with no edits reproduces exact original bytes. | **Counterexample Fixed** | *Counterexample*: `[]byte{0xff, 0xfe, 0x00, 0xd8}` (UTF-16LE BOM + lone high surrogate `U+D800`) decoded to `U+FFFD` and saved back as `0xff 0xfe 0xfd 0xff`. *Fix*: Added `validUTF16` check in `decodeBytes` (`encoding.go:64-66,171-185`) to reject unpaired surrogates. |
| **Optimistic Concurrency**: External disk modification after read causes `Save` to return `ErrChanged` without overwriting. | **Holds** | `unchangedBytes` verifies SHA-256, `os.SameFile`, and `info.Mode()` before temp-file creation and again before `os.Rename` (`file.go:202,224,287`). |
| **Converted Read-Only Enforcement**: Converted documents (`docx`, `pdf`) return `ErrReadOnly` across `Save`, `SaveAs`, `SaveAsOverwrite`, and `ReadMergeable`. | **Holds** | Checked in `encoded`, `SaveAs`, `SaveAsOverwrite`, and `ReadMergeable`. |

---

## 5. `internal/compare` — Directory & File Comparison

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Deterministic Sorted Output**: `CompareSources` returns entries sorted by `Path` regardless of filesystem or goroutine scheduling. | **Holds** | `paths` is sorted (`directory.go:102`), `result` is pre-allocated in order, and parallel local `equalSources` workers write only to their assigned `result[idx]`. |
| **Filter Error Visibility**: Unreadable subdirectories are NEVER silently dropped under `Filter != "" && KeepParents == false`. | **Counterexample Fixed** | *Counterexample*: `chmod 000` subdir under `Filter: "*.go", KeepParents: false` set `m.Error` on an uninserted `Metadata` struct, returning 0 rows and `err == nil`. *Fix*: Insert `result[childRel] = m` on non-context walk errors (`directory.go:344`) and preserve existing `p.Error` during ancestor propagation (`directory.go:240-243`). |
| **Symlink Containment**: Under `LinkFollow`, symlinks escaping `rootReal` or forming cycles are flagged with `m.Error` and never traversed. | **Holds** | `followLink` (`directory.go:354-368`) checks `filepath.Rel(rootReal, resolved)` and `seen[resolved]`. |

---

## 6. `internal/dirmerge` — Two-Way & Three-Way Directory Merge

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Non-Empty Destination & Symlink Safety**: `Write` refuses non-empty destinations and never writes outside `dest` via symlinks or `..` paths. | **Holds** | `Write` uses `os.OpenRoot(dest)` + `O_EXCL` (`merge.go:147-208`) and checks `filepath.IsLocal`. |
| **No Half-Written Output on Path Collisions**: Conflicting file/dir prefixes (`"a"` vs `"a/b"`) or colliding `.left`/`.right` outputs are rejected before any file is created. | **Counterexample Fixed** | *Counterexample*: `left = {"a": "x"}`, `right = {"a/b": "y"}` wrote `"a"` then failed `MkdirAll("a")`. *Fix*: Added `validateWriteTargets` pre-pass in `Write` (`merge.go:164,199-243`). |

---

## 7. `internal/table` — Tabular Parsing & Keyed Comparison

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Bijective Column Coordinates**: `ColLetter(col)` and `cellReference` are exact inverses for `0 <= col < 16384`. | **Holds** | Base-26 bijective numeration with `col++` / `col - 1`. |
| **Collision-Free Composite Keys**: Distinct tuples of cell strings never collide in keyed `Compare`. | **Counterexample Fixed** | *Counterexample*: `["a\x1fb", "c"]` and `["a", "b\x1fc"]` both produced `"a\x1fb\x1fc"`. *Fix*: Internal map lookups use length-prefixed encoding (`len:val`) while `Diff.Key` preserves `\x1f` display format (`table.go:310-347`). |
| **Tolerance Reflexivity & `+Inf`**: `within(x, x, tol)` holds for all `tol >= 0` (including `"+Inf"`). | **Counterexample Fixed** | *Counterexample*: `within("+Inf", "Inf", 0.1)` returned `false` because `math.Abs(Inf-Inf)` is `NaN`. *Fix*: Short-circuit `a == b` and reject `math.IsNaN(tol)` (`table.go:286-301`). |
| **XLSX & Multi-Sheet Fidelity**: `<v>` outside `<c>` and `<rPh>` phonetic runs in `sharedStrings.xml` do not corrupt cell values; duplicate sheet names are matched in order rather than overwritten. | **Counterexample Fixed** | Fixed `inV` guard (`inCell`), `inRPh` exclusion in `readShared`, and queue-based sheet matching in `CompareSheets`. |

---

## 8. `internal/picture` — Pixel Image Comparison

| Invariant | Status | Proof Sketch / Resolution |
|---|---|---|
| **Flip Involution & Commutativity**: `FlipH(FlipH(img)) == img`, `FlipV(FlipV(img)) == img`, `FlipH(FlipV(img)) == FlipV(FlipH(img))`. | **Holds** | Proven by coordinate bijections `x -> w-1-x` and `y -> h-1-y`. |
| **Cross-Aspect-Ratio Empty Corner Exclusion**: Pixels outside BOTH `a` and `b` (`!aok && !bok`) are not counted as `Differing`/`Exceeding` or painted red. | **Counterexample Fixed** | *Counterexample*: `Summarize(2x1, 1x2, 0)` counted `(1,1)` as differing & exceeding (4 instead of 3). *Fix*: Skip `!aok && !bok` in `Summarize` and `ToleranceMap`. |
| **Summary Bounds & Monotonicity**: `0 <= Exceeding <= Differing <= Total`, `Exceeding(tol)` is non-increasing in `tol`, and `Within(a, b, tol) == (SameSize && Exceeding == 0)`. | **Holds** | Every exceeding pixel increments both `Differing` and `Exceeding`; `dist <= tol1 <= tol2`. |

---

## 9. `internal/snapshot`, `internal/archive`, `internal/htmlview`, `internal/regfile`, `internal/updater`, `internal/extend`, `internal/pever`, `internal/remote`, `internal/hex`, `internal/paginate`, `internal/workspace`

- **`snapshot`**: Fixed `flag > 1`, `size > MaxInt64`, pre-allocation check `int(n) > r.Len()`, and trailing-byte rejection so `Encode`/`Decode` is a strict bijection on valid inputs.
- **`archive`**: Fixed `DetectFormat` to recognize empty ZIP files (`PK\x05\x06`).
- **`htmlview`**: Fixed `Blocks` panic on multi-byte Unicode case expansion (`İ`) via `asciiLower`, and prevented tag injection in `WriteReport` via `safeTag`.
- **`regfile`**: Fixed comment lines ending in `\` swallowing the next `[Key]` section.
- **`updater`**: Fixed `parseSemver` stripping multiple `'v'` prefixes (`"vV1.0.0"`), empty prerelease segments (`"1.0.0-alpha."`), and negative-sign prerelease tokens (`"-1"`).
- **`extend`**: Fixed 0-byte `capture.Write` failing at exact `16 MiB` limit and trailing JSON data detection.
- **`pever`**: Unified `.rsrc` section lookup between `Inspect` and `FileVersion`.
- **`remote/endpoint`**: Fixed tab-delimited `LoadSSHConfig` lines.
- **`hex`**: `Diff` symmetry and `Buffer` `Insert`/`Delete`/`Undo` invertibility hold.
- **`paginate`**: Content preservation, `<= width` runes/line, and `<= rows` lines/page hold for `width > 0 && rows > 0`.
- **`workspace`**: Relative path resolution against write-time cwd holds for `Session` and `Bundle`.
