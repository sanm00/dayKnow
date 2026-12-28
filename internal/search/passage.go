package search

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep option names and identifiers intact when weighing overlapping terms.
// FTS still receives only quoted, normalized tokens.
var symbols = regexp.MustCompile(`--[a-zA-Z][a-zA-Z0-9-]*|[A-Za-z][A-Za-z0-9]*[_.][a-zA-Z0-9_]+|[A-Za-z]*[a-z][A-Z][a-zA-Z0-9]*`)

func Anchors(query string) []string {
	if strings.ContainsAny(query, "\"\x60") || len(query) > 512 {
		return nil
	}
	return symbols.FindAllString(query, 8)
}

type PassageQuery struct {
	words, anchors, pairs, names    []string
	quantity, length, env, run, sdk bool
	how, function                   bool
	unit                            string
	identifiers, acronyms           []string
}

var quantityQuestion = regexp.MustCompile(`几位|最短|最长|至多|上限|多少|多久|几个|最少|最多|下限|几天|几次`)
var lengthQuestion = regexp.MustCompile(`几位|最短|最长|长度|how long|digits|length`)
var quantityUnit = regexp.MustCompile(`\bhow (?:many|much) +([a-z]{3,})\b`)
var measuredQuantity = regexp.MustCompile(`\b(?:[0-9]+|one|two|three|four|five|six|seven|eight|nine|ten) +[a-z]{3,}\b`)
var numberRange = regexp.MustCompile(`[0-9]+ *(?:到|至|[-–]|to) *[0-9]+ *(?:位|字符|digits|characters)`)
var commandIntent = regexp.MustCompile(`运行|执行|脚本|示例|注册|\b(?:run|script|execute|example|register)\b`)
var envName = regexp.MustCompile(`\b[A-Z][A-Z0-9]*_[A-Z0-9_]+\b`)
var namedTerm = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]+`)

// A phrase can be stronger than a conjunction scattered across a manual.
// Preserve mandatory acronyms and literal identifiers in technical questions.
var acronym = regexp.MustCompile(`\b[A-Z]{2,}\b`)

func (p PassageQuery) BroadenPhrase(query string) bool {
	return len(p.pairs) > 0 && len(p.anchors) == 0 && !acronym.MatchString(query) && Intent(query) == "question"
}
func (p PassageQuery) Broad() bool { return len(p.words) >= 3 }

func NewPassageQuery(query string, terms []string) PassageQuery {
	var p PassageQuery
	for _, a := range Anchors(query) {
		p.anchors = append(p.anchors, strings.ToLower(a))
		// A distinctive compound can stand alone in a comment. A short
		// product name still needs independent corroboration.
		if len(a) >= 7 && len(strings.Fields(IdentifierAlternative(a))) >= 3 {
			p.identifiers = append(p.identifiers, a)
		}
	}
	seen := map[string]bool{}
	for _, w := range terms {
		if !seen[w] && !stop(w) && utf8.RuneCountInString(w) > 1 {
			seen[w] = true
			p.words = append(p.words, w)
		}
	}
	// A capitalized name inside a question or a product with digits is
	// significant. Do not mistake sentence-initial capitalization for a name.
	han := strings.ContainsFunc(query, func(r rune) bool { return unicode.Is(unicode.Han, r) })
	for _, span := range namedTerm.FindAllStringIndex(query, 32) {
		w := query[span[0]:span[1]]
		name := strings.ToLower(w)
		capitalized := w[0] >= 'A' && w[0] <= 'Z' && (w[1] >= 'a' && w[1] <= 'z' || w[1] >= '0' && w[1] <= '9')
		if (span[0] > 0 || han && len(name) >= 5) && capitalized && concepts[name] == nil && !stop(name) {
			p.names = append(p.names, strings.ToLower(w))
		}
	}
	// In mixed-case questions an unrecognized uppercase technical term
	// can be the only thing distinguishing a product question from an
	// unrelated integration. Preserve standalone terms on relaxed matches.
	if strings.IndexFunc(query, unicode.IsLower) >= 0 {
		for _, a := range acronym.FindAllString(query, 32) {
			word := strings.ToLower(a)
			if len(word) >= 3 && concepts[word] == nil && !stop(word) && slices.Contains(p.words, word) {
				p.acronyms = append(p.acronyms, word)
			}
		}
	}
	lower := strings.ToLower(query)
	p.run = commandIntent.MatchString(lower)
	p.how = strings.HasPrefix(strings.TrimSpace(lower), "how ")
	p.function = slices.Contains(p.words, "function") || slices.Contains(p.words, "method")
	p.length = lengthQuestion.MatchString(lower) && (slices.Contains(p.words, "id") || han || strings.Contains(lower, "digits") || strings.Contains(lower, "characters"))
	p.sdk = containsWord(lower, "sdk") || containsWord(lower, "api")
	p.quantity = quantityQuestion.MatchString(query)
	if m := quantityUnit.FindStringSubmatch(lower); m != nil {
		p.unit = conceptKey(m[1])
	}
	p.env = strings.Contains(lower, "环境变量") || strings.Contains(lower, "environment variable")
	for i := 1; i < len(p.words); i++ {
		a, b := p.words[i-1], p.words[i]
		if a[0] < 128 && b[0] < 128 && strings.Contains(lower, a+" "+b) {
			p.pairs = append(p.pairs, a+" "+b)
		}
	}
	return p
}

// Direct grammatical variants give stronger support than a loose synonym.
func (p PassageQuery) verbForm(alias string) bool {
	if len(alias) < 6 || alias[0] >= 128 || !(strings.HasSuffix(alias, "ed") || strings.HasSuffix(alias, "ing")) {
		return false
	}
	for _, w := range p.words {
		if stem := strings.TrimSuffix(w, "e"); len(w) >= 4 && (alias == stem+"ed" || alias == stem+"ing") {
			return true
		}
	}
	return false
}

// Prefer lines that explain several terms together over a generic heading.
// Skip navigation lists, but keep fenced examples and source code eligible.
func (p PassageQuery) Best(body string, aliases []string) (int, string) {
	if len(p.words) < 2 && len(p.anchors) == 0 || !strings.Contains(body, "\n") {
		return 0, ""
	}
	var extra []string
	for _, a := range aliases {
		if len(p.anchors) == 0 && !slices.Contains(p.words, a) {
			extra = append(extra, a)
		}
	}
	best, offset := 0, 0
	var snippet string
	var heading string
	// Occasional words are more useful for choosing a passage than
	// terms repeated in most sections of a long manual.
	var rare map[string]bool
	if len(body) > 512 {
		lower := strings.ToLower(body)
		rare = map[string]bool{}
		for _, w := range p.words {
			rare[w] = strings.Count(lower, w) <= 3
		}
	}
	fenced := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
			continue
		}
		if !fenced && strings.HasPrefix(line, "#") {
			heading = strings.ToLower(line)
			continue
		}
		if line == "" || Navigation(line) {
			continue
		}
		lower := strings.ToLower(line)
		score, first, inherited := 0, len(lower), 0
		for _, w := range p.words {
			if rare != nil && containsWord(heading, w) {
				inherited++
			}
			if pos := strings.Index(lower, w); pos >= 0 && containsWord(lower, w) {
				score += 2
				if rare[w] {
					score += 2
				}
				first = min(first, pos)
			}
		}
		for _, a := range extra {
			if pos := strings.Index(lower, a); pos >= 0 && containsWord(lower, a) {
				score += 2
				if rare != nil && p.verbForm(a) {
					score += 3
				}
				if first == len(lower) {
					first = pos
				}
			}
		}
		anchor := len(lower)
		for _, a := range p.anchors {
			if pos := strings.Index(lower, a); pos >= 0 {
				score += 8
				if len(a) > 6 && !strings.ContainsAny(a, "_-.") && containsWord(lower, a) && (fenced || strings.Contains(lower, a+"(")) {
					score += 12
				}
				anchor = min(anchor, pos)
			}
		}
		if anchor < len(lower) {
			first = anchor
		}
		for _, name := range p.names {
			if containsWord(lower, name) {
				score += 5
				if qualified(lower, name) && strings.Contains(line, "."+strings.ToUpper(name[:1])+name[1:]) {
					score += 8
				}
			}
		}
		if fenced && strings.HasPrefix(line, "//") && score >= 8 {
			// A descriptive comment in a sample is prose, not a bare invocation.
			score += 4
		}
		if p.Broad() && (fenced || strings.Contains(line, "`")) && len(p.anchors) == 0 && !p.sdk {
			if bonus, at := p.symbolScore(line); bonus > 0 {
				score += bonus
				for _, name := range p.names {
					if len(name) >= 4 && strings.Contains(lower, name) && !containsWord(lower, name) {
						score += 16
						break
					}
				}
				first = len(strings.ToLower(line[:at]))
			}
		}
		if score == 0 {
			continue
		}
		score += p.formatBonus(line, lower, extra, score, fenced)
		if !fenced && strings.Contains(line, "`") && !strings.HasPrefix(line, "|") && !strings.HasSuffix(line, "`") {
			score++
		}
		for _, pair := range p.pairs {
			if strings.Contains(lower, pair) || strings.Contains(lower, strings.ReplaceAll(pair, " ", "-")) || strings.Contains(lower, strings.ReplaceAll(pair, " ", "_")) {
				score += 4
			} else if a, b, _ := strings.Cut(pair, " "); len(a) >= 5 && strings.Contains(lower, strings.TrimSuffix(a, "e")+"ed "+b) {
				score += 4
			}
		}
		// Prefer explanatory prose to command signatures or sample invocations.
		if strings.HasPrefix(line, "`") && strings.HasSuffix(line, "`") && strings.Count(line, "`") == 2 {
			score -= 4
		} else if fenced || strings.HasPrefix(line, "|") {
			score -= 2
		}

		score += min(4, inherited)
		if !fenced && inherited >= 2 && !strings.HasSuffix(line, "`") {
			score += 3
		}
		if score > best || score == best && strings.Contains(line, "`") && !strings.Contains(snippet, "`") {
			best, snippet, offset = score, line, utf8.RuneCountInString(lower[:first])
		}
	}
	if best < 4 {
		return 0, ""
	}
	return best, window(snippet, offset)
}

var namedCall = regexp.MustCompile("^[^()]*`" + `[a-zA-Z_][a-zA-Z0-9_.]*\([^)]*\)` + "`" + ` (?:function|method)\b`)

func (p PassageQuery) namesAPI(line, lower string) bool {
	for _, id := range inlineAPIs(line) {
		id = id[strings.LastIndexByte(id, '.')+1:]
		for _, part := range strings.Fields(strings.ToLower(IdentifierAlternative(id))) {
			if len(part) >= 4 && !containsWord(lower, part) && slices.Contains(p.names, part) {
				return true
			}
		}
	}
	return false
}

// formatBonus favors the form of evidence requested. A prose mention
// of an API or a command is weaker than the matching signature or invocation.
// This is only applied to lines that already have lexical support.
func (p PassageQuery) formatBonus(line, lower string, aliases []string, score int, fenced bool) int {
	bonus := 0
	if !fenced && score >= 6 {
		// Prefer an introduction to the requested steps over a description
		// of their outcome, especially when it introduces a worked example.
		if p.how && strings.HasSuffix(lower, ":") {
			example := strings.Contains(lower, "example") && !strings.Contains(line, "`") && utf8.RuneCountInString(line) <= 120
			if strings.HasPrefix(lower, "to ") || example {
				bonus += 9
			}
		}
		if p.function && strings.Contains(line, "`") && namedCall.MatchString(line) {
			bonus += 12
		}
	}
	// A product name can be embedded in an inline API identifier. Only
	// count a whole component with separate support from the surrounding text.
	if !fenced && score >= 4 && len(p.anchors) == 0 && len(p.names) > 0 && strings.HasSuffix(line, ":") && p.namesAPI(line, lower) {
		bonus += 8
	}
	if p.quantity && strings.ContainsAny(line, "0123456789") {
		bonus += 5
	}
	if p.unit != "" {
		// List numbering alone is not evidence of a quantity.
		for _, measurement := range measuredQuantity.FindAllString(lower, 8) {
			_, unit, _ := strings.Cut(measurement, " ")
			if conceptKey(strings.TrimSpace(unit)) == p.unit {
				bonus += 12
				break
			}
		}
	}
	if p.length && numberRange.MatchString(lower) {
		bonus += 16
	}
	if p.env {
		if envName.MatchString(line) {
			bonus += 4
			// An environment setting together with a matching action is stronger
			// than a general explanation of what environment variables are.
			for _, a := range aliases {
				if len(a) > 2 && containsWord(lower, a) {
					bonus += 20
					break
				}
			}
		}
		for _, w := range p.words {
			if w[0] < 128 && len(w) >= 4 && containsWord(line, strings.ToUpper(w)) {
				bonus += 10
				break
			}
		}
	}
	if p.sdk && strings.HasPrefix(line, "|") && strings.Contains(line, "(") && score >= 6 {
		bonus += 12
	}
	if p.run && p.invocation(lower, fenced, score) {
		bonus += 14
	}
	return bonus
}

func (p PassageQuery) invocation(line string, fenced bool, score int) bool {
	if len(p.names) > 0 {
		return fenced && score >= 6 && strings.HasPrefix(line, p.names[0]+" ")
	}
	if strings.Contains(line, "](") {
		return false
	}
	_, path, found := strings.Cut(line, "./")
	if !found {
		return false
	}
	path, _, _ = strings.Cut(path, "`")
	_, args, _ := strings.Cut(path, " ")
	return slices.ContainsFunc(p.words, func(w string) bool { return containsWord(args, w) })
}

// Supported checks relaxed matches only. A loose OR on a single word
// cannot substantiate a longer question. Count each distinct word once.
func (p PassageQuery) Supported(text, body string, aliases []string) bool {
	if !p.Broad() {
		return true
	}
	original := text
	text = strings.ToLower(text)
	if len(p.names) > 0 || len(p.acronyms) > 0 {
		lower := strings.ToLower(body)
		for _, term := range p.acronyms {
			if !containsWord(lower, term) && !containsWord(text, term) {
				return false
			}
		}
		for _, name := range p.names {
			if !containsWord(lower, name) && !containsWord(text, name) {
				return false
			}
		}
	}
	// Short notes concentrate a match in a single passage. Retain
	// the BM25 result even for a single concept in a paraphrase.
	if len(body) <= 384 && utf8.RuneCountInString(body) <= 96 {
		return true
	}
	for _, a := range p.anchors {
		explicit := strings.HasPrefix(a, "--") || strings.ContainsAny(a, "_.")
		if (explicit && strings.Contains(text, a)) || strings.Contains(text, a+"(") {
			return true
		}
	}
	for _, id := range p.identifiers {
		if containsWord(original, id) {
			return true
		}
	}
	if bonus, _ := p.symbolScore(original); bonus > 0 {
		return true
	}
	for _, name := range p.names {
		if qualified(text, name) {
			return true
		}
	}
	seen := map[string]bool{}
	for _, words := range [][]string{p.words, aliases} {
		for _, w := range words {
			if containsWord(text, w) {
				seen[conceptKey(w)] = true
			}
		}
	}

	need := max(2, (len(p.words)+3)/4)
	if len(p.words) >= 8 && len(seen) == 2 {
		if len(p.words) > 10 && !slices.ContainsFunc(p.words, func(w string) bool { return w[0] < 128 }) {
			return false
		}
		// Two unrelated single matches in a long question are weak.
		for w := range seen {
			if len(w) >= 4 && w[0] < 128 {
				return true
			}
		}
		return false
	}
	return len(seen) >= need
}

func qualified(text, name string) bool {
	pos := strings.Index(text, "."+name+"`")
	return pos > 0 && asciiWord(text[pos-1])
}
func containsWord(s, w string) bool {
	if w == "" {
		return false
	}
	if w[0] >= 128 {
		return strings.Contains(s, w)
	}
	for {
		i := strings.Index(s, w)
		if i < 0 {
			return false
		}
		end := i + len(w)
		if (i == 0 || !asciiWord(s[i-1])) && (end == len(s) || !asciiWord(s[end])) {
			return true
		}
		s = s[end:]
	}
}

func asciiWord(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

// Technical prose often explains an operation by naming it in a compound
// identifier. Only credit multiple distinct query terms within one symbol.
var compound = regexp.MustCompile(`[A-Za-z]+[a-z][A-Z][A-Za-z0-9]+`)

func (p PassageQuery) symbolScore(line string) (int, int) {
	best, at := 0, 0
	for _, span := range compound.FindAllStringIndex(line, 16) {
		token := line[span[0]:span[1]]
		parts := strings.Fields(strings.ToLower(IdentifierAlternative(token)))
		if len(parts) < 2 {
			continue
		}
		n := 0
		for _, w := range p.words {
			if len(w) > 2 && slices.Contains(parts, w) {
				n++
			}
		}
		// Two adjacent terms are also strong when the compound preserves
		// the exact query phrase, e.g. "session token" in SetSessionToken.
		if n == 2 && len(p.names) < 2 && best < 2 {
			for _, pair := range p.pairs {
				if len(pair) >= 11 && parts[len(parts)-2]+" "+parts[len(parts)-1] == pair {
					best, at = n, span[0]
					break
				}
			}
		}
		if n >= 3 && n > best {
			best, at = n, span[0]
		}
	}
	return best * 7, at
}
