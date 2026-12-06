package updater

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestSemVerStrictWeakOrderProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(909))
	pres := []string{"", "-alpha", "-alpha.1", "-alpha.beta", "-1", "-2", "-10", "-rc.1"}
	genVer := func() string {
		v := fmt.Sprintf("v%d.%d.%d%s", rng.Intn(3), rng.Intn(3), rng.Intn(3), pres[rng.Intn(len(pres))])
		if rng.Intn(4) == 0 {
			v += "+build.1"
		}
		return v
	}

	vers := make([]string, 40)
	for i := range vers {
		vers[i] = genVer()
	}

	for _, a := range vers {
		if IsNewer(a, a) {
			t.Fatalf("irreflexivity violated for %q", a)
		}
		for _, b := range vers {
			if IsNewer(a, b) && IsNewer(b, a) {
				t.Fatalf("asymmetry violated for %q and %q", a, b)
			}
			if IsNewer(a, b) {
				for _, c := range vers {
					if IsNewer(b, c) && !IsNewer(a, c) {
						t.Fatalf("transitivity violated: %q > %q > %q", a, b, c)
					}
				}
			}
		}
	}

	// Reject malformed prefixes and empty prerelease segments
	for _, bad := range []string{"vV1.0.0", "1.0.0-alpha.", "1.0.0-", "1.0.0-alpha..1"} {
		if _, _, ok := parseSemver(bad); ok {
			t.Fatalf("accepted invalid semver %q", bad)
		}
	}
}
