package main

import "testing"

func TestCourtFloors(t *testing.T) {
	for _, c := range courtDefs {
		b, err := courtFloor(c.Key)
		if err != nil {
			t.Fatal(err)
		}
		want := 512 * 256 / 2
		if c.Key == "philly" {
			want = 256 * 256 / 2
		}
		if len(b) != want {
			t.Fatalf("%s: %d bytes", c.Key, len(b))
		}
	}
	if len(silverLine()) != lineW*lineH*4 {
		t.Fatal("line strip size")
	}
}
