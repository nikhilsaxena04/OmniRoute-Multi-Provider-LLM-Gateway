package cache

import (
	"regexp"
	"strings"

	"github.com/nikhilsaxena04/omni-router/provider"
)

// Capture the complete subject before stemming or stopword removal. For example,
// both latency and speed can map to one embedding feature, but the requested
// subject must still agree. Keep case and word order for names and identifiers.
const questionSubject = `([A-Za-z]+(?:[ -][A-Za-z]+){0,5})`

var questionForms = []struct {
	fact string
	form *regexp.Regexp
}{
	{"acronym", regexp.MustCompile(`^(?i:what does) ([A-Z]{2,12}) (?i:stand for)$`)},
	{"acronym", regexp.MustCompile(`^(?i:expand|give the full meaning of the acronym|what is the full form of) ([A-Z]{2,12})$`)},
	{"capital", regexp.MustCompile(`^(?i:(?:what is|name|which city is) the capital of) ` + questionSubject + `$`)},
	{"runtime", regexp.MustCompile(`^(?i:(?:what is|explain|describe) (?:the )?(?:time complexity|(?:big[ -]o )?running time) of) ` + questionSubject + `$`)},
	{"definition", regexp.MustCompile(`^(?i:what is|define|give a definition of) ` + questionSubject + `$`)},
}

// Requests with contextual pronouns, polarity flips, conversions, code instructions,
// or digits stay exact-only because vector similarity ignores direction, negation, and quantities.
var unsafeSemanticPattern = regexp.MustCompile(`(?i)\b(my|our|your|this|that|current|today|latest|now|no|not|never|without|except|prohibit|forbid|ban|deny|allow|permit|convert|calculate|compute|print|return|write|implement|translate|versus|vs)\b|[0-9]`)
var httpRateLimitQuestion = regexp.MustCompile(`^(what|which) (http (status )?code|http status) (means|indicates|is (for|returned (when|for))) ('too many requests'|too many requests|rate limit(ing)?( / too many requests)?)$`)

var (
	aspectRe = regexp.MustCompile(`(?i)\b(population|area|currency|language|president|prime minister|space complexity|memory usage|pros|cons|disadvantages|syntax|example)\b`)
	unitRe   = regexp.MustCompile(`(?i)\b(celsius|fahrenheit|kelvin|usd|eur|inr|gbp|km|miles|meters|feet|kg|pounds|bytes|kb|mb|gb|seconds|ms|minutes|hours)\b`)
)

func semanticClass(messages []provider.Message) string {
	if len(messages) != 1 || messages[0].Role != "user" {
		return ""
	}
	text := strings.TrimSpace(messages[0].Content)
	if len(text) == 0 || len(text) > 256 || strings.ContainsAny(text, "\n\r\t`{};") {
		return ""
	}
	if strings.HasSuffix(text, "?") || strings.HasSuffix(text, ".") {
		text = strings.TrimSpace(text[:len(text)-1])
	}
	lower := strings.ToLower(text)
	if unsafeSemanticPattern.MatchString(lower) {
		return ""
	}
	if httpRateLimitQuestion.MatchString(lower) {
		return "http-rate-limit-status"
	}
	for _, question := range questionForms {
		match := question.form.FindStringSubmatch(text)
		if match != nil {
			if unsafeSemanticPattern.MatchString(match[1]) {
				return ""
			}
			return question.fact + ":" + match[1]
		}
	}

	var qualifiers []string
	if m := aspectRe.FindString(lower); m != "" {
		qualifiers = append(qualifiers, "aspect:"+m)
	}
	if m := unitRe.FindString(lower); m != "" {
		qualifiers = append(qualifiers, "unit:"+m)
	}
	if len(qualifiers) > 0 {
		return "general|" + strings.Join(qualifiers, "|")
	}
	return "general"
}

// Match metadata is checked before ranking or updating the winning entry.
type SemanticQuery struct {
	Class    string
	Embedder string
	Vector   []float32
}

func (q SemanticQuery) accepts(entry *Entry, partition string) bool {
	return entry.Partition == partition && q.Class != "" && entry.SemanticClass == q.Class &&
		q.Embedder != "" && entry.EmbedderVersion == q.Embedder &&
		len(q.Vector) > 0 && len(entry.Vector) == len(q.Vector)
}
