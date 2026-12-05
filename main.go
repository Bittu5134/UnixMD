package main

import (
	"bytes"
	"fmt"
	"os"

	"github.com/mappu/miqt/qt6"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)


func loadStyleSheet() string {
	if data, err := os.ReadFile("./style.css"); err == nil {
		return string(data)
	}
	return `{}`
}

func main() {

	//  Read File
	source, err := os.ReadFile("./temp/README.md")
	if err != nil {
		panic(err)
	}

	//  make markdown buffer
	var buf bytes.Buffer
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
	)
	if err := md.Convert(source, &buf); err != nil {
		panic(err)
	}

	// Temp Work
	// fmt.Print(buf.String())
	fmt.Print("Program Executed Successfully")

	if err := os.WriteFile("./temp/README.html", buf.Bytes(), 0644); err != nil {
		panic(err)
	}

	// The Window Stuff

	qt6.NewQApplication(os.Args)
	browser := qt6.NewQTextBrowser2()
	browser.SetWindowTitle("UnixMD")
	browser.Resize(800, 600)

	browser.Document().SetDefaultStyleSheet(loadStyleSheet())
	browser.SetHtml(buf.String())
	browser.StyleSheet()
	browser.SetOpenExternalLinks(false)
	browser.SetOpenLinks(false)
	browser.OnAnchorClicked(func(link *qt6.QUrl) {
		qt6.QDesktopServices_OpenUrl(link)
	})
	browser.Show()

	shortcut := qt6.NewQShortcut2(qt6.NewQKeySequence6(qt6.QKeySequence__Quit), browser.QObject)
	shortcut.OnActivated(func() {
		qt6.QCoreApplication_Quit()
	})
	qt6.QApplication_Exec()

}
