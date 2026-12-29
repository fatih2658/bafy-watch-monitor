package main

import (
	"bytes"
	"encoding/xml"
	"strconv"
)

func toastXML(title, text string, id int64, image string) string {
	esc := func(s string) string {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	pic := ""
	if image != "" {
		pic = `<image placement="appLogoOverride" src="` + esc(image) + `"/>`
	}
	// Ses programın kendi çanıdır; Windows'unki susturulur.
	return `<toast activationType="protocol" launch="` + clickPrefix + strconv.FormatInt(id, 10) + `"><visual><binding template="ToastGeneric"><text>` +
		esc(title) + `</text><text>` + esc(text) + `</text>` + pic + `</binding></visual><audio silent="true"/></toast>`
}
