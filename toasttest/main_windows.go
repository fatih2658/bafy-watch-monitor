// Windows bildirim kodunun duman testi (geçici).
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	self, _ := os.Executable()
	if len(os.Args) > 1 {
		os.WriteFile(self+".clicked", []byte(strings.Join(os.Args[1:], " ")), 0o600)
		return
	}
	if err := registerToast(self, ""); err != nil {
		fail(err)
	}
	for i := range 3 {
		if err := showToast(toastXML("Deneme <&> 🎉", "Türkçe metin: şğüİ", int64(i), "")); err != nil {
			fail(err)
		}
	}
	if err := showToast("<bozuk"); err == nil {
		fail(fmt.Errorf("bozuk XML hata vermedi"))
	} else {
		fmt.Println("beklenen hata:", err)
	}
	time.Sleep(time.Second)
	fmt.Println("TOAST OK")
}

func fail(err error) { fmt.Println("HATA:", err); os.Exit(1) }
