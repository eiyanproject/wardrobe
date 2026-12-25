package tagger

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ReadText reads English and Japanese with the tesseract program.
func ReadText(photo []byte) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "-l", "eng+jpn", "--psm", "6")
	cmd.Env = append(cmd.Environ(), "OMP_THREAD_LIMIT=2")
	cmd.Stdin = bytes.NewReader(photo)
	var out, bad bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &bad
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("tesseract: %w: %.200s", err, bad.String())
	}
	return strings.TrimSpace(out.String()), nil
}

// fabrics are the words for one material, in English and Japanese.
var fabrics = []struct{ name, words string }{
	{"cotton", "COTTON|綿|コットン"},
	{"wool", "WOOL|毛|ウール"},
	{"polyester", "POLYESTER|ポリエステル"},
	{"polyurethane", "POLYURETHANE|ELASTANE|SPANDEX|ポリウレタン"},
	{"nylon", "NYLON|POLYAMIDE|ナイロン"},
	{"acrylic", "ACRYLIC|アクリル"},
	{"linen", "LINEN|FLAX|麻|リネン"},
	{"silk", "SILK|絹|シルク"},
	{"cashmere", "CASHMERE|カシミヤ|カシミア"},
	{"rayon", "RAYON|VISCOSE|レーヨン"},
	{"leather", "LEATHER|革|レザー"},
}

var (
	between = regexp.MustCompile(`([\p{Han}\p{Hiragana}\p{Katakana}ー])[ \t]+([\p{Han}\p{Hiragana}\p{Katakana}ー])`)
	sizes   = regexp.MustCompile(`(?:SIZE|サイズ)[ \t:.]*(XXS|XS|XXXL|XXL|XL|[2-5]XL|LL|3L|S|M|L|\d{1,3})(?:[^0-9A-Z]|$)`)
	anyOf   = func() string {
		all := []string{}
		for _, f := range fabrics {
			all = append(all, f.words)
		}
		return strings.Join(all, "|")
	}()
	percentFirst = regexp.MustCompile(`(\d{1,3})[ \t]*%[ \t]*(` + anyOf + `)`)
	fabricFirst  = regexp.MustCompile(`(` + anyOf + `)[ \t:]*(\d{1,3})[ \t]*%`)
)

// readLabel finds the size and material in the text of a label. It is empty
// for what it is not sure of. The brand is not guessed: nothing in the text
// tells a brand from any other word.
func readLabel(text string) (size, material string) {
	text = strings.ToUpper(text)
	for { // each match shares a letter with the next, so once is not enough
		joined := between.ReplaceAllString(text, "$1$2")
		if joined == text {
			break
		}
		text = joined
	}
	if m := sizes.FindStringSubmatch(text); m != nil {
		size = m[1]
	}

	// Labels write either order, and only one of them makes sense throughout.
	for _, way := range []struct {
		find         *regexp.Regexp
		word, number int
	}{{fabricFirst, 1, 2}, {percentFirst, 2, 1}} {
		parts, total := []string{}, 0
		for _, m := range way.find.FindAllStringSubmatch(text, -1) {
			n, _ := strconv.Atoi(m[way.number])
			total += n
			parts = append(parts, fabric(m[way.word])+" "+strconv.Itoa(n)+"%")
		}
		if total != 100 {
			continue // a piece is missing, or belongs to something else
		}
		if len(parts) == 1 {
			return size, strings.TrimSuffix(parts[0], " 100%")
		}
		return size, strings.Join(parts, ", ")
	}
	return size, ""
}

func fabric(word string) string {
	for _, f := range fabrics {
		for w := range strings.SplitSeq(f.words, "|") {
			if w == word {
				return f.name
			}
		}
	}
	return ""
}
