package sos

import "testing"

func TestPurgeTargets(t *testing.T) {
	tests := []struct {
		name   string
		target string
		key    string
		want   bool
	}{
		{name: "bucket root covers a key at the root", target: "", key: "a.txt", want: true},
		{name: "bucket root covers a nested key", target: "", key: "dir/a.txt", want: true},
		{name: "prefix covers a key under it", target: "dir/", key: "dir/a.txt", want: true},
		{name: "prefix covers a nested key under it", target: "dir/", key: "dir/sub/a.txt", want: true},
		{name: "prefix covers the folder marker itself", target: "dir/", key: "dir/", want: true},
		{name: "prefix doesn't cover a sibling sharing its name", target: "dir/", key: "dir2/a.txt", want: false},
		{name: "object covers itself", target: "a.txt", key: "a.txt", want: true},
		{name: "object doesn't cover a key it prefixes", target: "a.txt", key: "a.txt.bak", want: false},
		{name: "object doesn't cover a folder of the same name", target: "dir", key: "dir/a.txt", want: false},
		{name: "object doesn't cover a sibling sharing its name", target: "dir", key: "dir2/a.txt", want: false},
		{name: "nested object covers itself", target: "dir/a.txt", key: "dir/a.txt", want: true},
		{name: "nested object doesn't cover a key it prefixes", target: "dir/a.txt", key: "dir/a.txt.bak", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := purgeTargets(tt.target, tt.key); got != tt.want {
				t.Errorf("purgeTargets(%q, %q) = %v, want %v", tt.target, tt.key, got, tt.want)
			}
		})
	}
}
