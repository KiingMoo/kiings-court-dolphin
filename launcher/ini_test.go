package main
import ("os";"path/filepath";"strings";"testing")
func TestIni(t *testing.T){
 p:=filepath.Join(t.TempDir(),"Dolphin.ini")
 os.WriteFile(p,[]byte("[Core]\nEnableCheats = False\nFoo = 1\n[General]\nISOPaths = 0\n"),0o644)
 for _,s:=range [][3]string{{"Core","EnableCheats","True"},{"General","ISOPaths","1"},{"General","ISOPath0","C:\\g"},{"Analytics","Enabled","False"}}{ if err:=setIni(p,s[0],s[1],s[2]);err!=nil{t.Fatal(err)}}
 b,_:=os.ReadFile(p); s:=string(b); t.Log(s)
 if !strings.Contains(s,"EnableCheats = True")||strings.Contains(s,"False\nFoo")||!strings.Contains(s,"ISOPath0 = C:\\g")||!strings.Contains(s,"[Analytics]\nEnabled = False"){t.Fatal("bad ini")}
}
func TestGame(t *testing.T){
 d:=t.TempDir(); a:=filepath.Join(d,"a.iso"); os.WriteFile(a,append([]byte("GNZE69"),make([]byte,100)...),0o644)
 b:=filepath.Join(d,"b.iso"); os.WriteFile(b,append([]byte("SLUS20"),make([]byte,100)...),0o644)
 if s,_:=gameCheck(a);s!="ok"{t.Fatal(s)}
 if s,_:=gameCheck(b);s!="wrong"{t.Fatal(s)}
}

func mk(t *testing.T, name string, data []byte) string {
	p := filepath.Join(t.TempDir(), name)
	os.WriteFile(p, append(data, make([]byte, 400)...), 0o644)
	return p
}
func TestGameIDs(t *testing.T) {
	rvz := func(id string) []byte { b := make([]byte, 0x58); copy(b, "RVZ\x01"); return append(b, []byte(id)...) }
	ciso := func(id string) []byte { b := make([]byte, 0x8000); copy(b, "CISO"); return append(b, []byte(id)...) }
	cases := []struct{ n string; d []byte; want string }{
		{"NBA Street Vol 2.iso", []byte("GNZE69"), "ok"},
		{"NBA Street V3.iso", []byte("GN3E69"), "wrong"},
		{"NBA Street V3.rvz", rvz("GN3E69"), "wrong"},
		{"NBA Street Vol 2.rvz", rvz("GNZE69"), "ok"},
		{"x.ciso", ciso("GNZE69"), "ok"},
		{"x.ciso", ciso("GN3E69"), "wrong"},
		{"NBA Street Vol 2 PAL.iso", []byte("GNZP69"), "wrong"},
		{"NBA Street.gcz", []byte("anything"), "wrong"},
		{"ps2.iso", []byte("\x00\x00\x00\x00\x00\x00"), "wrong"},
	}
	for _, c := range cases {
		s, note := gameCheck(mk(t, c.n, c.d))
		if s != c.want { t.Errorf("%s: got %s want %s", c.n, s, c.want) }
		if s == "wrong" && strings.Contains(c.n, "V3") { t.Log(note) }
	}
}
