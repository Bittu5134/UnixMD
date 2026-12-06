package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"math"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/mappu/miqt/qt6"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

func loadStyleSheet() string {
	if data, err := os.ReadFile("./style.css"); err == nil {
		return string(data)
	}
	return ""
}

var (
	preBlockRegex      = regexp.MustCompile(`(?s)<pre\b[^>]*>.*?</pre>`)
	fnIDRegex          = regexp.MustCompile(`<(li|sup)\s+id="(fn(?:ref)?:[^"]+)">`)
	trailingPreNewline = regexp.MustCompile(`\n((?:</span>)*</code></pre>)$`)
)

var imgNoWidthRegex = regexp.MustCompile(`<img\b([^>]*?)>`)

func capImageWidths(htmlStr string, maxImgWidth int) string {
	return imgNoWidthRegex.ReplaceAllStringFunc(htmlStr, func(tag string) string {
		if strings.Contains(strings.ToLower(tag), "width=") {
			return tag
		}
		return strings.TrimSuffix(tag, ">") + fmt.Sprintf(` width="%d">`, maxImgWidth)
	})
}

func loadHtml(body string) string {
	clean := fnIDRegex.ReplaceAllString(body, `<$1 id="$2"><a name="$2"></a>`)
	clean = strings.ReplaceAll(clean, ` style="display:flex;"`, "")
	clean = capImageWidths(clean, 880)
	clean = preBlockRegex.ReplaceAllStringFunc(clean, func(block string) string {
		block = strings.Replace(block, "background-color:#282a36;", "", 1)
		block = trailingPreNewline.ReplaceAllString(block, "$1")
		return `<table class="code-block" width="100%"><tr><td>` + block + `</td></tr></table>`
	})
	if data, err := os.ReadFile("./app.html"); err == nil {
		return strings.Replace(string(data), "[[DATA]]", clean, 1)
	}
	return clean
}

func main() {
	// Read File
	mdPath := "./temp/README.md"
	source, err := os.ReadFile(mdPath)
	if err != nil {
		panic(err)
	}

	// Make markdown buffer
	var buf bytes.Buffer
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			extension.DefinitionList,
			extension.Typographer,
			highlighting.NewHighlighting(
				highlighting.WithStyle("base16-snazzy"),
				highlighting.WithFormatOptions(
					chromahtml.WithClasses(false),
					chromahtml.WithLineNumbers(false),
					chromahtml.PreventSurroundingPre(false),
				),
			),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
		),
	)
	if err := md.Convert(source, &buf); err != nil {
		panic(err)
	}

	fmt.Println("Program Executed Successfully")

	if err := os.WriteFile("./temp/README.html", buf.Bytes(), 0644); err != nil {
		panic(err)
	}

	// The Window Stuff
	qt6.NewQApplication(os.Args)
	browser := qt6.NewQTextBrowser2()
	browser.SetWindowTitle("UnixMD")
	browser.Resize(800, 600)

	browser.Document().SetDocumentMargin(32)
	const (
		maxWidth = 980.0
		minPad   = 32.0
		)
	updateMargins := func() {
			vw := float64(browser.Viewport().Width())
			sidePad := minPad
			if vw > maxWidth+2*minPad {
				sidePad = math.Floor((vw - maxWidth) / 2.0) - 2
			}
			root := browser.Document().RootFrame()
			f := root.FrameFormat()
			f.SetTopMargin(24)
			f.SetBottomMargin(24)
			f.SetLeftMargin(sidePad)
			f.SetRightMargin(sidePad)
			root.SetFrameFormat(f)
		}
	browser.OnResizeEvent(func(super func(e *qt6.QResizeEvent), e *qt6.QResizeEvent) {
		super(e)
		updateMargins()
	})

	browser.Document().SetDefaultStyleSheet(loadStyleSheet())
	browser.SetLineWrapMode(qt6.QTextEdit__WidgetWidth)
	browser.SetHorizontalScrollBarPolicy(qt6.ScrollBarAsNeeded)
	browser.SetSearchPaths([]string{filepath.Dir(mdPath)})
	browser.SetHtml(loadHtml(buf.String()))
	browser.SetOpenExternalLinks(false)
	browser.SetOpenLinks(false)
	browser.OnAnchorClicked(func(link *qt6.QUrl) {
		if link.Scheme() == "" && link.HasFragment() {
			browser.ScrollToAnchor(link.Fragment())
			return
		}
		qt6.QDesktopServices_OpenUrl(link)
	})
	browser.Show()

	shortcut := qt6.NewQShortcut2(qt6.NewQKeySequence6(qt6.QKeySequence__Quit), browser.QObject)
	shortcut.OnActivated(func() {
		qt6.QCoreApplication_Quit()
	})
	qt6.QApplication_Exec()
}
