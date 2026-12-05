# UnixMD Parser Test

This is a standard paragraph with **bold text**, *italic text*, ***bold italic***, and `inline code`. You can also test ~~strikethrough~~ if GFM is enabled.

---

## Headings & Blockquotes

### Third-Level Heading

> "Simplicity is prerequisite for reliability."
> — Edsger W. Dijkstra

## Lists

### Unordered List
* First item
* Second item
  * Nested item A
  * Nested item B
* Third item

### Ordered List
1. Read the `.md` file with `os.ReadFile`
2. Convert bytes to HTML using `goldmark`
3. Render the HTML inside `QTextBrowser`

### Task List (GFM Extension)
- [x] Initialize Go module
- [x] Parse Markdown to HTML
- [ ] Render in Qt window

## Code Block

```go
package main

import "fmt"

func main() {
	fmt.Println("Hello from UnixMD!")
}

