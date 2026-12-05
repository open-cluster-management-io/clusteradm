// Copyright Contributors to the Open Cluster Management project
package parse

import (
	"reflect"
	"testing"
)

func TestLabels(t *testing.T) {
	cases := []struct {
		name        string
		labels      []string
		want        map[string]string
		wantErr     bool
		wantErrText string
	}{
		{
			name:   "nil input",
			labels: nil,
			want:   map[string]string{},
		},
		{
			name:   "empty input",
			labels: []string{},
			want:   map[string]string{},
		},
		{
			name:   "single pair",
			labels: []string{"key=value"},
			want:   map[string]string{"key": "value"},
		},
		{
			name:   "multiple pairs",
			labels: []string{"key1=value1", "key2=value2"},
			want:   map[string]string{"key1": "value1", "key2": "value2"},
		},
		{
			name:   "duplicate key keeps the last value",
			labels: []string{"key=first", "key=second"},
			want:   map[string]string{"key": "second"},
		},
		{
			name:   "empty value",
			labels: []string{"key="},
			want:   map[string]string{"key": ""},
		},
		{
			name:   "empty key",
			labels: []string{"=value"},
			want:   map[string]string{"": "value"},
		},
		{
			name:        "missing separator",
			labels:      []string{"novalue"},
			wantErr:     true,
			wantErrText: "error parsing label 'novalue'. Expected to be of the form: key=value",
		},
		{
			name:        "too many separators",
			labels:      []string{"a=b=c"},
			wantErr:     true,
			wantErrText: "error parsing label 'a=b=c'. Expected to be of the form: key=value",
		},
		{
			name:        "error stops before later pairs are applied",
			labels:      []string{"ok=value", "bad", "later=ignored"},
			wantErr:     true,
			wantErrText: "error parsing label 'bad'. Expected to be of the form: key=value",
		},
		{
			name:        "empty string is not a pair",
			labels:      []string{""},
			wantErr:     true,
			wantErrText: "error parsing label ''. Expected to be of the form: key=value",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Labels(c.labels)
			if c.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if err.Error() != c.wantErrText {
					t.Fatalf("expected error %q, got %q", c.wantErrText, err.Error())
				}
				if got != nil {
					t.Fatalf("expected nil map on error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("expected %v, got %v", c.want, got)
			}
		})
	}
}

func TestUniqueNames(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  []string
	}{
		{
			name:  "nil input",
			names: nil,
			want:  []string{},
		},
		{
			name:  "empty input",
			names: []string{},
			want:  []string{},
		},
		{
			name:  "single name",
			names: []string{"addon"},
			want:  []string{"addon"},
		},
		{
			name:  "preserves first-seen order",
			names: []string{"a", "b", "c"},
			want:  []string{"a", "b", "c"},
		},
		{
			name:  "drops later duplicates",
			names: []string{"a", "b", "a", "c", "b"},
			want:  []string{"a", "b", "c"},
		},
		{
			name:  "trims surrounding whitespace",
			names: []string{"  addon  ", "\tother\n"},
			want:  []string{"addon", "other"},
		},
		{
			name:  "treats trimmed duplicates as the same name",
			names: []string{" addon ", "addon", "  addon"},
			want:  []string{"addon"},
		},
		{
			name:  "skips empty and whitespace-only names",
			names: []string{"", "  ", "a", "\t", "b"},
			want:  []string{"a", "b"},
		},
		{
			name:  "all empty",
			names: []string{"", " ", "\t"},
			want:  []string{},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := UniqueNames(c.names)
			if got == nil {
				t.Fatalf("expected empty slice, got nil")
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("expected %v, got %v", c.want, got)
			}
		})
	}
}
