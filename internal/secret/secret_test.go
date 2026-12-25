package secret

import "testing"

func TestRoundTrip(t *testing.T) {
	for _, in := range []string{"", "p@ss wörd", "密碼"} {
		tok, err := Encrypt(in)
		if err != nil {
			t.Fatal(err)
		}
		if in != "" && tok == in {
			t.Fatalf("token equals input")
		}
		out, err := Decrypt(tok)
		if err != nil || out != in {
			t.Fatalf("got %q, %v; want %q", out, err, in)
		}
	}
}
