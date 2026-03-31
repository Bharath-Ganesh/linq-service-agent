package phone

import "testing"

func TestToE164(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"217-979-4568", "+12179794568"},
		{"+12179794568", "+12179794568"},
		{"(217) 979-4568", "+12179794568"},
	}
	for _, tt := range tests {
		if got := ToE164(tt.in); got != tt.want {
			t.Errorf("ToE164(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
