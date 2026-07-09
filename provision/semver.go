package provision

import (
	"strconv"
	"strings"
)

type semverVersion struct {
	major      int
	minor      int
	patch      int
	prerelease []string
	original   string
	valid      bool
}

func parseSemver(s string) semverVersion {
	base := strings.SplitN(s, "+", 2)[0]
	pre := ""
	if parts := strings.SplitN(base, "-", 2); len(parts) == 2 {
		base = parts[0]
		pre = parts[1]
	}

	core := strings.Split(base, ".")
	if len(core) != 3 {
		return semverVersion{original: s}
	}
	major, err := strconv.Atoi(core[0])
	if err != nil {
		return semverVersion{original: s}
	}
	minor, err := strconv.Atoi(core[1])
	if err != nil {
		return semverVersion{original: s}
	}
	patch, err := strconv.Atoi(core[2])
	if err != nil {
		return semverVersion{original: s}
	}

	var prerelease []string
	if pre != "" {
		prerelease = strings.Split(pre, ".")
	}
	return semverVersion{
		major:      major,
		minor:      minor,
		patch:      patch,
		prerelease: prerelease,
		original:   s,
		valid:      true,
	}
}

func IsPrereleaseVersion(s string) bool {
	return len(parseSemver(s).prerelease) > 0
}

// CompareVersions returns 1 if a is newer than b, -1 if older, and 0 if equal.
func CompareVersions(a, b string) int {
	va := parseSemver(a)
	vb := parseSemver(b)
	if !va.valid || !vb.valid {
		return strings.Compare(a, b)
	}
	if va.major != vb.major {
		return cmpInt(va.major, vb.major)
	}
	if va.minor != vb.minor {
		return cmpInt(va.minor, vb.minor)
	}
	if va.patch != vb.patch {
		return cmpInt(va.patch, vb.patch)
	}
	return comparePrerelease(va.prerelease, vb.prerelease)
}

func cmpInt(a, b int) int {
	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

func comparePrerelease(a, b []string) int {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	if len(a) == 0 {
		return 1
	}
	if len(b) == 0 {
		return -1
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		ai, aerr := strconv.Atoi(a[i])
		bi, berr := strconv.Atoi(b[i])
		switch {
		case aerr == nil && berr == nil:
			if ai != bi {
				return cmpInt(ai, bi)
			}
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				if c > 0 {
					return 1
				}
				return -1
			}
		}
	}
	return cmpInt(len(a), len(b))
}
