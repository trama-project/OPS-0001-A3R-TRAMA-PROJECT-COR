package urlnorm

import "testing"

func TestPln0037TransportConversion(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		transport string
		want      string
		ok        bool
	}{
		{
			name:      "no transport keeps https",
			raw:       "https://github.com/x/y",
			transport: "",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "no transport keeps scp",
			raw:       "git@github.com:x/y",
			transport: "",
			want:      "git@github.com:x/y",
			ok:        true,
		},
		{
			name:      "https to ssh",
			raw:       "https://github.com/x/y",
			transport: "ssh",
			want:      "git@github.com:x/y",
			ok:        true,
		},
		{
			name:      "https already https",
			raw:       "https://github.com/x/y",
			transport: "https",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "scp to https",
			raw:       "git@github.com:x/y",
			transport: "https",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "scp already ssh",
			raw:       "git@github.com:x/y",
			transport: "ssh",
			want:      "git@github.com:x/y",
			ok:        true,
		},
		{
			name:      "ssh with git user to https",
			raw:       "ssh://git@github.com/x/y",
			transport: "https",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "ssh with git user already ssh",
			raw:       "ssh://git@github.com/x/y",
			transport: "ssh",
			want:      "ssh://git@github.com/x/y",
			ok:        true,
		},
		{
			name:      "ssh without user to https",
			raw:       "ssh://github.com/x/y",
			transport: "https",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "ssh without user already ssh",
			raw:       "ssh://github.com/x/y",
			transport: "ssh",
			want:      "ssh://github.com/x/y",
			ok:        true,
		},
		{
			name:      "uppercase scheme and host https to ssh",
			raw:       "HTTPS://GitHub.COM/X/Y.git",
			transport: "ssh",
			want:      "git@GitHub.COM:X/Y.git",
			ok:        true,
		},
		{
			name:      "uppercase scheme and host ssh to https",
			raw:       "SSH://git@GitHub.COM/X/Y.git",
			transport: "https",
			want:      "https://GitHub.COM/X/Y.git",
			ok:        true,
		},
		{
			name:      "uppercase host scp to https",
			raw:       "git@GitHub.COM:X/Y.git",
			transport: "https",
			want:      "https://GitHub.COM/X/Y.git",
			ok:        true,
		},
		{
			name:      "git extension preserved to ssh",
			raw:       "https://github.com/x/y.git",
			transport: "ssh",
			want:      "git@github.com:x/y.git",
			ok:        true,
		},
		{
			name:      "git extension preserved to https",
			raw:       "git@github.com:x/y.git",
			transport: "https",
			want:      "https://github.com/x/y.git",
			ok:        true,
		},
		{
			name:      "subgroups to ssh",
			raw:       "https://github.com/a/b/c",
			transport: "ssh",
			want:      "git@github.com:a/b/c",
			ok:        true,
		},
		{
			name:      "subgroups to https",
			raw:       "ssh://git@github.com/a/b/c",
			transport: "https",
			want:      "https://github.com/a/b/c",
			ok:        true,
		},
		{
			name:      "https default port to ssh",
			raw:       "https://github.com:443/x/y",
			transport: "ssh",
			want:      "git@github.com:x/y",
			ok:        true,
		},
		{
			name:      "ssh default port with user to https",
			raw:       "ssh://git@github.com:22/x/y",
			transport: "https",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "ssh default port without user to https",
			raw:       "ssh://github.com:22/x/y",
			transport: "https",
			want:      "https://github.com/x/y",
			ok:        true,
		},
		{
			name:      "https other port not converted",
			raw:       "https://github.com:8443/x/y",
			transport: "ssh",
			want:      "https://github.com:8443/x/y",
			ok:        false,
		},
		{
			name:      "ssh other port not converted",
			raw:       "ssh://git@github.com:2222/x/y",
			transport: "https",
			want:      "ssh://git@github.com:2222/x/y",
			ok:        false,
		},
		{
			name:      "https other port already requested",
			raw:       "https://github.com:8443/x/y",
			transport: "https",
			want:      "https://github.com:8443/x/y",
			ok:        true,
		},
		{
			name:      "ssh other port already requested",
			raw:       "ssh://git@github.com:2222/x/y",
			transport: "ssh",
			want:      "ssh://git@github.com:2222/x/y",
			ok:        true,
		},
		{
			name:      "ssh other user not converted",
			raw:       "ssh://deploy@github.com/x/y",
			transport: "https",
			want:      "ssh://deploy@github.com/x/y",
			ok:        false,
		},
		{
			name:      "ssh other user already requested",
			raw:       "ssh://deploy@github.com/x/y",
			transport: "ssh",
			want:      "ssh://deploy@github.com/x/y",
			ok:        true,
		},
		{
			name:      "https with user already requested",
			raw:       "https://user@github.com/x/y",
			transport: "https",
			want:      "https://user@github.com/x/y",
			ok:        true,
		},
		{
			name:      "ipv6 https not converted",
			raw:       "https://[::1]/x/y",
			transport: "ssh",
			want:      "https://[::1]/x/y",
			ok:        false,
		},
		{
			name:      "ipv6 ssh not converted",
			raw:       "ssh://git@[::1]/x/y",
			transport: "https",
			want:      "ssh://git@[::1]/x/y",
			ok:        false,
		},
		{
			name:      "ipv6 scp not converted",
			raw:       "git@[::1]:x/y",
			transport: "https",
			want:      "git@[::1]:x/y",
			ok:        false,
		},
		{
			name:      "ipv6 ssh already requested",
			raw:       "ssh://git@[::1]/x/y",
			transport: "ssh",
			want:      "ssh://git@[::1]/x/y",
			ok:        true,
		},
		{
			name:      "tilde https not converted",
			raw:       "https://github.com/~user/repo",
			transport: "ssh",
			want:      "https://github.com/~user/repo",
			ok:        false,
		},
		{
			name:      "tilde ssh not converted",
			raw:       "ssh://git@github.com/~user/repo",
			transport: "https",
			want:      "ssh://git@github.com/~user/repo",
			ok:        false,
		},
		{
			name:      "tilde scp not converted",
			raw:       "git@github.com:~user/repo",
			transport: "https",
			want:      "git@github.com:~user/repo",
			ok:        false,
		},
		{
			name:      "leading slash scp not converted",
			raw:       "git@github.com:/x/y",
			transport: "https",
			want:      "git@github.com:/x/y",
			ok:        false,
		},
		{
			name:      "percent https not converted",
			raw:       "https://github.com/x%41y",
			transport: "ssh",
			want:      "https://github.com/x%41y",
			ok:        false,
		},
		{
			name:      "percent ssh not converted",
			raw:       "ssh://git@github.com/x%41y",
			transport: "https",
			want:      "ssh://git@github.com/x%41y",
			ok:        false,
		},
		{
			name:      "percent scp not converted",
			raw:       "git@github.com:x%41y",
			transport: "https",
			want:      "git@github.com:x%41y",
			ok:        false,
		},
		{
			name:      "query https not converted",
			raw:       "https://github.com/x/y?ref=main",
			transport: "ssh",
			want:      "https://github.com/x/y?ref=main",
			ok:        false,
		},
		{
			name:      "query ssh not converted",
			raw:       "ssh://git@github.com/x/y?ref=main",
			transport: "https",
			want:      "ssh://git@github.com/x/y?ref=main",
			ok:        false,
		},
		{
			name:      "fragment https not converted",
			raw:       "https://github.com/x/y#main",
			transport: "ssh",
			want:      "https://github.com/x/y#main",
			ok:        false,
		},
		{
			name:      "backslash https not converted",
			raw:       `https://github.com/x\y`,
			transport: "ssh",
			want:      `https://github.com/x\y`,
			ok:        false,
		},
		{
			name:      "backslash ssh not converted",
			raw:       `ssh://git@github.com/x\y`,
			transport: "https",
			want:      `ssh://git@github.com/x\y`,
			ok:        false,
		},
		{
			name:      "file scheme not converted to ssh",
			raw:       "file:///tmp/x",
			transport: "ssh",
			want:      "file:///tmp/x",
			ok:        false,
		},
		{
			name:      "file scheme not converted to https",
			raw:       "file:///tmp/x",
			transport: "https",
			want:      "file:///tmp/x",
			ok:        false,
		},
		{
			name:      "local path not converted",
			raw:       "./repo",
			transport: "ssh",
			want:      "./repo",
			ok:        false,
		},
		{
			name:      "http not converted",
			raw:       "http://github.com/x/y",
			transport: "ssh",
			want:      "http://github.com/x/y",
			ok:        false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ForTransport(tc.raw, tc.transport)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("ForTransport(%q, %q) = %q, %v; want %q, %v", tc.raw, tc.transport, got, ok, tc.want, tc.ok)
			}
			if tc.ok && got != tc.raw {
				in, err := NormalizeWith(tc.raw, Policy{})
				if err != nil {
					t.Fatalf("NormalizeWith(%q) = %v", tc.raw, err)
				}
				out, err := NormalizeWith(got, Policy{})
				if err != nil {
					t.Fatalf("NormalizeWith(%q) = %v", got, err)
				}
				if in != out {
					t.Errorf("normalization invariant broken: %q != %q", in, out)
				}
			}
		})
	}
}

func TestPln0037TransportNormalizationInvariant(t *testing.T) {
	pairs := []struct {
		raw       string
		transport string
		want      string
	}{
		{"https://github.com/x/y", "ssh", "git@github.com:x/y"},
		{"https://github.com/x/y.git", "ssh", "git@github.com:x/y.git"},
		{"git@github.com:x/y.git", "https", "https://github.com/x/y.git"},
		{"ssh://git@github.com:22/x/y", "https", "https://github.com/x/y"},
		{"ssh://github.com/x/y.git", "https", "https://github.com/x/y.git"},
	}
	for _, tc := range pairs {
		got, ok := ForTransport(tc.raw, tc.transport)
		if !ok || got != tc.want {
			t.Fatalf("ForTransport(%q, %q) = %q, %v; want %q, true", tc.raw, tc.transport, got, ok, tc.want)
		}
		in, err := NormalizeWith(tc.raw, Policy{})
		if err != nil {
			t.Fatalf("NormalizeWith(%q) = %v", tc.raw, err)
		}
		out, err := NormalizeWith(got, Policy{})
		if err != nil {
			t.Fatalf("NormalizeWith(%q) = %v", got, err)
		}
		if in != out {
			t.Errorf("ForTransport(%q, %q): normalized %q vs %q", tc.raw, tc.transport, in, out)
		}
	}
}

func TestPln0037PointerHTTPSAndOriginGitAreTheSameLoom(t *testing.T) {
	pointer := "https://github.com/x/loom"
	origin := "git@github.com:x/loom"

	pointerNorm, err := NormalizeWith(pointer, Policy{})
	if err != nil {
		t.Fatal(err)
	}
	originNorm, err := NormalizeWith(origin, Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if pointerNorm != originNorm {
		t.Fatalf("pointer %q normalizes to %q, origin %q to %q", pointer, pointerNorm, origin, originNorm)
	}

	asSSH, ok := ForTransport(pointer, "ssh")
	if !ok || asSSH != origin {
		t.Fatalf("ForTransport(pointer, ssh) = %q, %v", asSSH, ok)
	}
	convertedNorm, err := NormalizeWith(asSSH, Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if convertedNorm != pointerNorm {
		t.Errorf("converted pointer normalizes to %q, want %q", convertedNorm, pointerNorm)
	}
}
