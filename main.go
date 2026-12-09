package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mappu/miqt/qt6"
	_ "github.com/toshi-kuji/fasthighlight/lang/all"
	fhlmd "github.com/toshi-kuji/fasthighlight/markdown/v2"
	"github.com/yuin/goldmark-alert"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"
	stdhtml "html"
)

// Configuration

const (
	maxContentWidth = 980
	minSidePad      = 32
	watchDebounceMs = 150
	resizeDebounce  = 40
	imagePollMs     = 100
	imageCacheDir   = "unixmd-cache"
)

//go:embed app.html style.css
var embeddedAssets embed.FS

// Regexes, Caches & Markdown Parser

var (
	preBlockRegex      = regexp.MustCompile(`(?s)<pre\b[^>]*>.*?</pre>`)
	fnIDRegex          = regexp.MustCompile(`<(li|sup)\s+id="(fn(?:ref)?:[^"]+)">`)
	trailingPreNewline = regexp.MustCompile(`\n((?:</span>)*</code></pre>)$`)
	imgTagRegex        = regexp.MustCompile(`<img\b[^>]*>`)
	imgBlockRegex      = regexp.MustCompile(`(?m)^(?:<p>)?(<img\b[^>]*>)(?:</p>)?$`)
	imgSrcRegex        = regexp.MustCompile(`\bsrc="([^"]+)"`)
	imgWidthRegex      = regexp.MustCompile(`\bwidth="([^"]*)"`)
	remoteImgRegex     = regexp.MustCompile(`<img\b[^>]*?\bsrc="(https?://[^"]+)"`)
	alertRegex         = regexp.MustCompile(`(?s)<div class="markdown-alert markdown-alert-(\w+)">(.*?)</div>`)
	alertSVGRegex      = regexp.MustCompile(`(?s)<svg.*?</svg>`)

	imgWidthCache        = map[string]int{}
	appPrefix, appSuffix string
	defaultStyleSheet    string

	fhlExt = &fhlmd.Extension{}

	mdParser = parser.New(
		parser.WithAutoHeadingID(),
		parser.WithExtensions(
			alert.NewParser(),
			extension.NewGFMParser(),
			extension.NewFootnoteParser(),
			extension.NewDefinitionListParser(),
			extension.NewTypographerParser(),
			fhlExt,
		),
	)

	mdRenderer = html.New(
		html.WithUnsafe(),
		html.WithExtensions(
			alert.NewHTMLRenderer(),
			extension.NewGFMHTMLRenderer(),
			extension.NewFootnoteHTMLRenderer(),
			extension.NewDefinitionListHTMLRenderer(),
			fhlExt,
		),
	)

	httpClient = &http.Client{Timeout: 10 * time.Second}
)

type imageReady struct {
	url   string
	local string
	err   error
}

func init() {
	if css, err := embeddedAssets.ReadFile("style.css"); err == nil {
		defaultStyleSheet = string(css)
	}
	if tpl, err := embeddedAssets.ReadFile("app.html"); err == nil {
		if before, after, ok := strings.Cut(string(tpl), "[[DATA]]"); ok {
			appPrefix, appSuffix = before, after
		}
	}
}

func cachedImagePath(url, cacheDir string) string {
	sum := sha256.Sum256([]byte(url))
	ext := filepath.Ext(strings.SplitN(filepath.Base(url), "?", 2)[0])
	if ext == "" {
		ext = ".img"
	}
	return filepath.Join(cacheDir, hex.EncodeToString(sum[:])+ext)
}

func fetchRemoteImage(url, cacheDir, local string) error {
	if err := os.MkdirAll(cacheDir, 0700); err != nil {
		return err
	}

	resp, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("remote image %s: %s", url, resp.Status)
	}

	tmp, err := os.CreateTemp(cacheDir, "dl-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	tmp.Close()
	if err := os.Rename(tmpName, local); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func startRemoteDownloads(body, cacheDir string, pending map[string]bool, resolved map[string]string, done chan<- imageReady) {
	if !strings.Contains(body, "<img") {
		return
	}
	for _, m := range remoteImgRegex.FindAllStringSubmatch(body, -1) {
		url := m[1]
		if _, ok := resolved[url]; ok || pending[url] {
			continue
		}
		local := cachedImagePath(url, cacheDir)
		if _, err := os.Stat(local); err == nil {
			resolved[url] = local
			continue
		}
		pending[url] = true
		go func(key, dst string) {
			err := fetchRemoteImage(stdhtml.UnescapeString(key), cacheDir, dst)
			done <- imageReady{url: key, local: dst, err: err}
		}(url, local)
	}
}

// HTML & Image Processing

func capImageWidths(body, baseDir string, resolved map[string]string, maxWidth int) string {
	if !strings.Contains(body, "<img") {
		return body
	}
	return imgTagRegex.ReplaceAllStringFunc(body, func(tag string) string {
		srcIdx := imgSrcRegex.FindStringSubmatchIndex(tag)
		if srcIdx == nil {
			return tag
		}
		src := tag[srcIdx[2]:srcIdx[3]]

		var imgPath string
		if local, ok := resolved[src]; ok {
			tag = tag[:srcIdx[2]] + local + tag[srcIdx[3]:]
			imgPath = local
		} else if strings.Contains(src, "://") {
			return tag
		} else {
			imgPath = filepath.Join(baseDir, src)
		}

		wIdx := imgWidthRegex.FindStringSubmatchIndex(tag)
		if wIdx != nil && wIdx[2] != wIdx[3] {
			if explicit, err := strconv.Atoi(tag[wIdx[2]:wIdx[3]]); err != nil || explicit <= maxWidth {
				return tag
			}
			return tag[:wIdx[2]] + strconv.Itoa(maxWidth) + tag[wIdx[3]:]
		}

		width, ok := imgWidthCache[imgPath]
		if !ok {
			r := qt6.NewQImageReader3(imgPath)
			width = r.Size().Width()
			r.Delete()
			imgWidthCache[imgPath] = width
		}
		if width <= maxWidth {
			return tag
		}

		wStr := strconv.Itoa(maxWidth)
		if wIdx != nil {
			return tag[:wIdx[2]] + wStr + tag[wIdx[3]:]
		}
		if strings.HasSuffix(tag, "/>") {
			return tag[:len(tag)-2] + ` width="` + wStr + `"/>`
		}
		return tag[:len(tag)-1] + ` width="` + wStr + `">`
	})
}

func formatAlerts(body string) string {
	matches := alertRegex.FindAllStringSubmatchIndex(body, -1)
	if len(matches) == 0 {
		return body
	}
	var out strings.Builder
	out.Grow(len(body))
	last := 0
	for _, m := range matches {
		out.WriteString(body[last:m[0]])
		out.WriteString(`<table class="alert alert-`)
		out.WriteString(body[m[2]:m[3]])
		out.WriteString(`" width="100%"><tr><td>`)
		out.WriteString(alertSVGRegex.ReplaceAllString(body[m[4]:m[5]], ""))
		out.WriteString(`</td></tr></table>`)
		last = m[1]
	}
	out.WriteString(body[last:])
	return out.String()
}

func loadHTML(body string) string {
	clean := body
	if strings.Contains(clean, `id="fn`) {
		clean = fnIDRegex.ReplaceAllString(clean, `<$1 id="$2"><a name="$2"></a>`)
	}
	if strings.Contains(clean, "markdown-alert") {
		clean = formatAlerts(clean)
	}
	if strings.Contains(clean, "<blockquote>") {
		clean = strings.ReplaceAll(clean, "<blockquote>", `<table class="quote" width="100%"><tr><td>`)
		clean = strings.ReplaceAll(clean, "</blockquote>", `</td></tr></table>`)
	}
	if strings.Contains(clean, "<img") {
		clean = imgBlockRegex.ReplaceAllString(clean, `<p class="img-block">$1</p>`)
	}
	if strings.Contains(clean, "<pre") {
		clean = preBlockRegex.ReplaceAllStringFunc(clean, func(block string) string {
			block = trailingPreNewline.ReplaceAllString(block, "$1")
			return `<table class="code-block" width="100%"><tr><td>` + block + `</td></tr></table>`
		})
	}
	return appPrefix + clean + appSuffix
}

func openWindow(inputFile string) {
	// Window & Widget Setup

	browser := qt6.NewQTextBrowser2()
	browser.SetWindowTitle(filepath.Base(inputFile) + " — UnixMD")
	browser.Resize(800, 600)
	browser.Document().SetDocumentMargin(0)
	browser.Document().SetDefaultStyleSheet(defaultStyleSheet)
	browser.SetAttribute(qt6.WA_DeleteOnClose)
	browser.SetLineWrapMode(qt6.QTextEdit__WidgetWidth)
	browser.SetHorizontalScrollBarPolicy(qt6.ScrollBarAsNeeded)
	browser.SetOpenExternalLinks(false)
	browser.SetOpenLinks(false)

	resizeTimer := qt6.NewQTimer()
	resizeTimer.SetSingleShot(true)
	resizeTimer.SetParent(browser.QObject)

	reloadTimer := qt6.NewQTimer()
	reloadTimer.SetSingleShot(true)
	reloadTimer.SetParent(browser.QObject)

	imagePoll := qt6.NewQTimer()
	imagePoll.SetParent(browser.QObject)

	watcher := qt6.NewQFileSystemWatcher()
	watcher.SetParent(browser.QObject)

	// State

	var (
		currentDir       string
		currentBody      string
		hasImages        bool
		watchedFile      string
		pendingReload    string
		lastSidePad      = -1
		lastContentWidth = -1
		history          = []string{}
		historyIndex     = -1
		resolved         = map[string]string{} // remote URL -> local path
		pendingImg       = map[string]bool{}
		imageDone        = make(chan imageReady, 64)
	)
	baseCacheDir, err := os.UserCacheDir()
	if err != nil {
		baseCacheDir = os.TempDir()
	}
	cacheDir := filepath.Join(baseCacheDir, imageCacheDir)

	// Layout & Document Helpers

	preserveScroll := func(fn func()) {
		pos := browser.VerticalScrollBar().Value()
		fn()
		browser.VerticalScrollBar().SetValue(pos)
	}

	contentWidth := func() int {
		w := browser.Viewport().Width() - minSidePad*2
		if w > maxContentWidth {
			return maxContentWidth
		}
		return max(w, 1)
	}

	updateMargins := func(force bool) {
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

	display := func() {
		browser.SetHtml(capImageWidths(currentBody, currentDir, resolved, lastContentWidth))
		updateMargins(true)
	}

	openMarkdown := func(path string, addToHistory bool) (int, error) {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return 0, err
		}
		source, err := os.ReadFile(absPath)
		if err != nil {
			return 0, err
		}

		doc := mdParser.Parse(source)
		var buf strings.Builder
		buf.Grow(len(source) * 2)
		if err := mdRenderer.Render(&buf, source, doc); err != nil {
			return 0, err
		}

		if absPath != watchedFile {
			if watchedFile != "" {
				watcher.RemovePath(watchedFile)
			}
			watcher.AddPath(absPath)
			watchedFile = absPath
		}

		for k := range imgWidthCache {
			if filepath.Dir(k) == filepath.Dir(absPath) {
				delete(imgWidthCache, k)
			}
		}

		currentDir = filepath.Dir(absPath)
		lastContentWidth = contentWidth()
		currentBody = loadHTML(buf.String())
		hasImages = strings.Contains(currentBody, "<img")

		browser.SetSearchPaths([]string{currentDir})
		startRemoteDownloads(currentBody, cacheDir, pendingImg, resolved, imageDone)
		if len(pendingImg) > 0 && !imagePoll.IsActive() {
			imagePoll.Start(imagePollMs)
		}
		display()
		if !hasImages {
			currentBody = ""
		}

		if addToHistory {
			history = append(history[:historyIndex+1], absPath)
			historyIndex = len(history) - 1
		}
		return len(source), nil
	}

	// Event Handlers

	resizeTimer.OnTimeout(func() {
		cw := contentWidth()
		if !hasImages || cw == lastContentWidth {
			return
		}
		lastContentWidth = cw
		preserveScroll(display)
	})

	browser.OnResizeEvent(func(super func(e *qt6.QResizeEvent), e *qt6.QResizeEvent) {
		super(e)
		updateMargins(false)
		if hasImages {
			resizeTimer.Start(resizeDebounce)
		}
	})

	reloadTimer.OnTimeout(func() {
		if pendingReload == "" {
			return
		}
		preserveScroll(func() {
			if _, err := openMarkdown(pendingReload, false); err != nil {
				fmt.Fprintf(os.Stderr, "Error reloading %s: %v\n", pendingReload, err)
			}
		})
	})

	watcher.OnFileChanged(func(path string) {
		pendingReload = path
		if len(watcher.Files()) == 0 {
			watcher.AddPath(path)
		}
		reloadTimer.Start(watchDebounceMs)
	})

	imagePoll.OnTimeout(func() {
		changed := false
	drain:
		for {
			select {
			case r := <-imageDone:
				delete(pendingImg, r.url)
				if r.err != nil {
					fmt.Fprintf(os.Stderr, "%v\n", r.err)
					continue
				}
				resolved[r.url] = r.local
				changed = true
			default:
				break drain
			}
		}
		if len(pendingImg) == 0 {
			imagePoll.Stop()
		}
		if changed && hasImages {
			preserveScroll(display)
		}
	})

	browser.OnAnchorClicked(func(link *qt6.QUrl) {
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
					ctrlDown := qt6.QGuiApplication_KeyboardModifiers()&qt6.ControlModifier != 0
					if ctrlDown {
						openWindow(target)
						return
					}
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

	// Shortcuts

	bind := func(fn func(), keys ...string) {
		for _, k := range keys {
			seq := qt6.NewQKeySequence2(k)
			sc := qt6.NewQShortcut2(seq, browser.QObject)
			seq.Delete()
			sc.OnActivated(fn)
		}
	}

	quitSeq := qt6.NewQKeySequence6(qt6.QKeySequence__Quit)
	quit := qt6.NewQShortcut2(quitSeq, browser.QObject)
	quitSeq.Delete()
	quit.OnActivated(func() {
		qt6.QCoreApplication_Quit()
	})

	bind(func() {
		browser.Close()
	}, "Ctrl+W")

	baseFont := browser.Document().DefaultFont()
	bind(func() { browser.ZoomIn() }, "Ctrl+=")
	bind(func() { browser.ZoomOut() }, "Ctrl+-")
	bind(func() { browser.Document().SetDefaultFont(baseFont) }, "Ctrl+0")

	bind(func() {
		if browser.IsFullScreen() {
			browser.ShowNormal()
		} else {
			browser.ShowFullScreen()
		}
	}, "Ctrl+F", "F11")

	bind(func() {
		if historyIndex > 0 {
			historyIndex--
			_, _ = openMarkdown(history[historyIndex], false)
		}
	}, "Ctrl+Z", "Alt+Left")

	bind(func() {
		if historyIndex < len(history)-1 {
			historyIndex++
			_, _ = openMarkdown(history[historyIndex], false)
		}
	}, "Ctrl+Y", "Alt+Right")

	bind(func() {
		if len(history) > 0 && history[historyIndex] != history[0] {
			_, _ = openMarkdown(history[0], true)
		}
	}, "Ctrl+H", "Alt+Home")

	bind(func() { filePicker(browser.QWidget) }, "Ctrl+O")

	// Initial Load & Show

	size, err := openMarkdown(inputFile, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening %s: %v\n", inputFile, err)
		browser.Delete()
		return
	}
	fmt.Printf("UnixMD: %s (%d bytes)\n", inputFile, size)

	browser.Show()
}

func filePicker(window *qt6.QWidget) {
	paths := qt6.QFileDialog_GetOpenFileNames4(
		window,
		"Open Markdown File",
		"",
		"Markdown Files (*.md *.markdown);;All Files (*)",
	)
	if len(paths) > 0 {
		hasMd := false
		for _, path := range paths {
			if strings.HasSuffix(strings.ToLower(path), ".md") || strings.HasSuffix(strings.ToLower(path), ".markdown") {
				openWindow(path)
				hasMd = true
			}
		}
		if hasMd {
			window.Close()
		}
	}
}

func openHome() {
	home := qt6.NewQWidget2()
	home.SetWindowTitle("UnixMD")
	home.Resize(800, 600)
	home.SetAttribute(qt6.WA_DeleteOnClose)
	home.SetAcceptDrops(true)

	// Layout
	layout := qt6.NewQVBoxLayout(home)
	layout.SetContentsMargins(48, 48, 48, 36)
	layout.SetSpacing(10)

	title := qt6.NewQLabel3("UnixMD")
	title.SetAlignment(qt6.AlignCenter)
	title.SetStyleSheet("font-size: 32px; font-weight: bold;")

	sub := qt6.NewQLabel3("Drop a Markdown file here or open one below")
	sub.SetAlignment(qt6.AlignCenter)
	sub.SetStyleSheet("font-size: 14px; color: gray;")

	openBtn := qt6.NewQPushButton3("Open File")
	openBtn.SetFixedSize2(220, 48)
	openBtn.SetCursor(qt6.NewQCursor2(qt6.PointingHandCursor))
	openBtn.SetStyleSheet("font-size: 15px; font-weight: 600;")
	openBtn.OnClicked(func() { filePicker(home) })

	keys := qt6.NewQLabel3(`
		<table cellspacing="6" style="font-size: 12px; color: gray;">
			<tr><td align="right"><b>Ctrl+O</b></td><td>Open File</td><td width="24"></td><td align="right"><b>Ctrl+Z / Y</b></td><td>Back / Forward</td></tr>
			<tr><td align="right"><b>Ctrl+W</b></td><td>Close Window</td><td></td><td align="right"><b>Ctrl+H</b></td><td>Home</td></tr>
			<tr><td align="right"><b>Ctrl+Q</b></td><td>Quit</td><td></td><td align="right"><b>Ctrl+= / -</b></td><td>Zoom In / Out</td></tr>
			<tr><td align="right"><b>F11</b></td><td>Fullscreen</td><td></td><td align="right"><b>Ctrl+0</b></td><td>Reset Zoom</td></tr>
		</table>
	`)
	keys.SetAlignment(qt6.AlignCenter)

	layout.AddStretch()
	layout.AddWidget(title.QWidget)
	layout.AddWidget(sub.QWidget)
	layout.AddSpacing(18)
	layout.AddWidget3(openBtn.QWidget, 0, qt6.AlignHCenter)
	layout.AddStretch()
	layout.AddWidget(keys.QWidget)

	home.OnDragEnterEvent(func(super func(e *qt6.QDragEnterEvent), e *qt6.QDragEnterEvent) {
		if e.MimeData().HasUrls() {
			e.AcceptProposedAction()
		}
	})

	home.OnDragMoveEvent(func(super func(e *qt6.QDragMoveEvent), e *qt6.QDragMoveEvent) {
		if e.MimeData().HasUrls() {
			e.AcceptProposedAction()
		}
	})

	home.OnDropEvent(func(super func(e *qt6.QDropEvent), e *qt6.QDropEvent) {
		for _, url := range e.MimeData().Urls() {
			path := url.ToLocalFile()
			if strings.HasSuffix(strings.ToLower(path), ".md") || strings.HasSuffix(strings.ToLower(path), ".markdown") {
				openWindow(path)
			}
		}
		e.AcceptProposedAction()
	})

	// Shortcuts
	bind := func(fn func(), key string) {
		seq := qt6.NewQKeySequence2(key)
		sc := qt6.NewQShortcut2(seq, home.QObject)
		seq.Delete()
		sc.OnActivated(fn)
	}
	bind(func() { filePicker(home) }, "Ctrl+O")
	bind(func() { home.Close() }, "Ctrl+W")
	bind(func() { qt6.QCoreApplication_Quit() }, "Ctrl+Q")

	home.Show()
}

func main() {
	qt6.NewQApplication(os.Args)

	// inputFile := "./temp/README.md"
	inputFile := ""
	if len(os.Args) > 1 {
		inputFile = os.Args[1]
	}

	if inputFile != "" {
		if _, err := os.Stat(inputFile); err != nil {
			fmt.Fprintf(os.Stderr, "Cannot open %s: %v\n", inputFile, err)
			openHome()
		} else {
			openWindow(inputFile)
		}
	} else {
		openHome()
	}
	qt6.QApplication_Exec()
}
