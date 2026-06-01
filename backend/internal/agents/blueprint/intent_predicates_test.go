package blueprint

import "testing"

func TestIsDraftSaveRequest(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"simpan dulu slot 6-10", true},
		{"buatkan proposal kisi-kisi ini", true},
		{"simpan pengaturan", false},
	}
	for _, c := range cases {
		if got := IsDraftSaveRequest(c.msg); got != c.want {
			t.Fatalf("IsDraftSaveRequest(%q) = %v, want %v", c.msg, got, c.want)
		}
	}
}

func TestIsExplicitProposalFallbackCommand(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"buatkan proposal 10 slot kisi-kisi", true},
		{"langsung buatkan 10 slot sekarang", true},
		{"Ya, bantu kau menambahkan slot kisi-kisi, kita akan membuat 40 soal, dan kita sudah membuat 5 saat ini, masih kurang 35 lagi", false},
		{"generate 5 slot kisi-kisi", false},
		{"susun 8 kisi-kisi", false},
		{"aku ingin membuat kisi-kisi", false},
		{"buatkan 10 soal pilihan ganda", false},
	}
	for _, c := range cases {
		if got := IsExplicitProposalFallbackCommand(c.msg); got != c.want {
			t.Errorf("IsExplicitProposalFallbackCommand(%q) = %v, want %v", c.msg, got, c.want)
		}
	}
}
