package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/mappu/miqt/qt6"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

const (
	maxContentWidth = 980
	minSidePad      = 32
	maxImageWidth   = 720
)

var (
	preBlockRegex      = regexp.MustCompile(`(?s)<pre\b[^>]*>.*?</pre>`)
	fnIDRegex          = regexp.MustCompile(`<(li|sup)\s+id="(fn(?:ref)?:[^"]+)">`)
	trailingPreNewline = regexp.MustCompile(`\n((?:</span>)*</code></pre>)$`)
	imgTagRegex        = regexp.MustCompile(`<img\b[^>]*>`)
	imgSrcRegex        = regexp.MustCompile(`\bsrc="([^"]+)"`)
	imgWidthRegex      = regexp.MustCompile(`\bwidth="([^"]*)"`)

	mdParser = goldmark.New(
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
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
)

func capImageWidths(body, baseDir string) string {
	return imgTagRegex.ReplaceAllStringFunc(body, func(tag string) string {
		w := imgWidthRegex.FindStringSubmatch(tag)
		if len(w) == 2 && w[1] != "" {
			return tag
		}
		src := imgSrcRegex.FindStringSubmatch(tag)
		if len(src) < 2 || strings.Contains(src[1], "://") {
			return tag
		}
		r := qt6.NewQImageReader3(filepath.Join(baseDir, src[1]))
		width := r.Size().Width()
		r.Delete()
		if width <= maxImageWidth {
			return tag
		}
		attr := fmt.Sprintf(`width="%d"`, maxImageWidth)
		if len(w) == 2 {
			return imgWidthRegex.ReplaceAllString(tag, attr)
		}
		if strings.HasSuffix(tag, "/>") {
			return strings.TrimSuffix(tag, "/>") + " " + attr + "/>"
		}
		return strings.TrimSuffix(tag, ">") + " " + attr + ">"
	})
}

func loadHTML(body, baseDir string) string {
	clean := fnIDRegex.ReplaceAllString(body, `<$1 id="$2"><a name="$2"></a>`)
	clean = strings.ReplaceAll(clean, ` style="display:flex;"`, "")
	clean = capImageWidths(clean, baseDir)
	clean = preBlockRegex.ReplaceAllStringFunc(clean, func(block string) string {
		block = strings.Replace(block, "background-color:#282a36;", "", 1)
		block = trailingPreNewline.ReplaceAllString(block, "$1")
		return `<table class="code-block" width="100%"><tr><td>` + block + `</td></tr></table>`
	})
	if tpl, err := os.ReadFile("./app.html"); err == nil {
		return strings.Replace(string(tpl), "[[DATA]]", clean, 1)
	}
	return clean
}

var lastSidePad = -1

func updateMargins(browser *qt6.QTextBrowser, force bool) {
	sidePad := minSidePad
	if pad := (browser.Viewport().Width() - maxContentWidth) / 2; pad > sidePad {
		sidePad = pad
	}
	if !force && sidePad == lastSidePad {
		return
	}
	lastSidePad = sidePad

	root := browser.Document().RootFrame()
	f := root.FrameFormat()
	f.SetTopMargin(24)
	f.SetBottomMargin(24)
	f.SetLeftMargin(float64(sidePad))
	f.SetRightMargin(float64(sidePad))
	root.SetFrameFormat(f)
}

func main() {
	qt6.NewQApplication(os.Args)

	browser := qt6.NewQTextBrowser2()
	browser.SetWindowTitle("UnixMD")
	browser.Resize(800, 600)
	browser.Document().SetDocumentMargin(0)
	if css, err := os.ReadFile("./style.css"); err == nil {
		browser.Document().SetDefaultStyleSheet(string(css))
	}
	browser.SetLineWrapMode(qt6.QTextEdit__WidgetWidth)
	browser.SetHorizontalScrollBarPolicy(qt6.ScrollBarAsNeeded)
	browser.SetOpenExternalLinks(false)
	browser.SetOpenLinks(false)

	var currentDir string
	history := []string{}
	historyIndex := -1
	openMarkdown := func(path string, addToHistory bool) ([]byte, error) {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		source, err := os.ReadFile(absPath)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := mdParser.Convert(source, &buf); err != nil {
			return nil, err
		}
		currentDir = filepath.Dir(absPath)
		browser.SetSearchPaths([]string{currentDir})
		browser.SetHtml(loadHTML(buf.String(), currentDir))
		updateMargins(browser, true)
		if addToHistory {
			history = append(history[:historyIndex+1], absPath)
			historyIndex = len(history) - 1
		}
		return buf.Bytes(), nil
	}

	rendered, err := openMarkdown("./temp/README.md", true)
	if err != nil {
		panic(err)
	}
	fmt.Println("Program Executed Successfully")
	if err := os.WriteFile("./temp/README.html", rendered, 0644); err != nil {
		panic(err)
	}

	browser.OnResizeEvent(func(super func(e *qt6.QResizeEvent), e *qt6.QResizeEvent) {
		super(e)
		updateMargins(browser, false)
	})

	browser.OnAnchorClicked(func(link *qt6.QUrl) {
		fmt.Println("Link clicked:", link.ToString())
		if link.Scheme() == "" && link.Path() == "" && link.HasFragment() {
			browser.ScrollToAnchor(link.Fragment())
			return
		}
		if link.Scheme() == "" && link.Path() != "" {
			target := link.Path()
			if !filepath.IsAbs(target) {
				target = filepath.Join(currentDir, target)
			}
			if info, err := os.Stat(target); err == nil && !info.IsDir() {
				if strings.EqualFold(filepath.Ext(target), ".md") {
					if _, err := openMarkdown(target, true); err == nil {
						if link.HasFragment() {
							browser.ScrollToAnchor(link.Fragment())
						}
						return
					}
				} else {
					_ = exec.Command("xdg-open", target).Start()
					return
				}
			}
		}
		qt6.QDesktopServices_OpenUrl(link)
	})

	shortcut := qt6.NewQShortcut2(qt6.NewQKeySequence6(qt6.QKeySequence__Quit), browser.QObject)
	shortcut.OnActivated(func() {
		qt6.QCoreApplication_Quit()
	})

	back := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+z"), browser.QObject)
	back.OnActivated(func() {
		if historyIndex > 0 {
			historyIndex--
			if _, err := openMarkdown(history[historyIndex], false); err == nil {
				fmt.Println("Going back:", len(history), history[historyIndex])
			}
		}
	})

	forward := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+y"), browser.QObject)
	forward.OnActivated(func() {
		if historyIndex < len(history)-1 {
			historyIndex++
			if _, err := openMarkdown(history[historyIndex], false); err == nil {
				fmt.Println("Going forward:", len(history), history[historyIndex])
			}
		}
	})

	home := qt6.NewQShortcut2(qt6.NewQKeySequence2("Ctrl+h"), browser.QObject)
	home.OnActivated(func() {
		if len(history) > 0 && history[historyIndex] != history[0] {
			if _, err := openMarkdown(history[0], true); err == nil {
				fmt.Println("Going Home:", len(history), history[0])
			}
		}
	})

	browser.Show()
	qt6.QApplication_Exec()
}
