package hsn

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Entry represents an HSN/SAC code with metadata.
type Entry struct {
	Code        string
	Description string
	GSTRate     float64
	Keywords    []string
}

// Match is a scored HSN lookup result.
type Match struct {
	Entry
	Score float64 // 0.0 to 1.0
}

// Lookup provides HSN code resolution with multiple fallback layers.
type Lookup struct {
	db    *pgxpool.Pool
	index map[string][]Entry // keyword → entries
}

func NewLookup(db *pgxpool.Pool) *Lookup {
	l := &Lookup{
		db:    db,
		index: make(map[string][]Entry),
	}
	l.buildIndex()
	return l
}

func (l *Lookup) buildIndex() {
	for _, entry := range commonCodes {
		for _, kw := range entry.Keywords {
			kw = strings.ToLower(kw)
			l.index[kw] = append(l.index[kw], entry)
		}
	}
}

// Resolve finds the best HSN code for an item description.
// Priority: owner history → static lookup → AI suggestion → nil.
func (l *Lookup) Resolve(ctx context.Context, ownerID, description string, aiSuggestion *string) *Match {
	desc := strings.ToLower(strings.TrimSpace(description))

	// Layer 1: Owner's historical mapping
	if match := l.fromOwnerHistory(ctx, ownerID, desc); match != nil {
		return match
	}

	// Layer 2: Static keyword lookup
	if match := l.fromStatic(desc); match != nil {
		return match
	}

	// Layer 3: AI suggestion (from Gemini response)
	if aiSuggestion != nil && *aiSuggestion != "" {
		// Validate the AI-suggested code exists in our data
		for _, entry := range commonCodes {
			if entry.Code == *aiSuggestion {
				return &Match{Entry: entry, Score: 0.7}
			}
		}
		// Accept the AI code even if not in our list (it might be valid)
		return &Match{
			Entry: Entry{Code: *aiSuggestion, Description: description},
			Score: 0.5,
		}
	}

	return nil
}

// RecordMapping saves an owner's confirmed HSN mapping for future lookups.
func (l *Lookup) RecordMapping(ctx context.Context, ownerID, keyword, hsnCode string, gstRate float64) error {
	_, err := l.db.Exec(ctx,
		`INSERT INTO owner_hsn_mappings (owner_id, item_keyword, hsn_code, gst_rate, usage_count)
		 VALUES ($1, $2, $3, $4, 1)
		 ON CONFLICT (owner_id, item_keyword) DO UPDATE
		 SET hsn_code = $3, gst_rate = $4, usage_count = owner_hsn_mappings.usage_count + 1`,
		ownerID, strings.ToLower(keyword), hsnCode, gstRate,
	)
	return err
}

func (l *Lookup) fromOwnerHistory(ctx context.Context, ownerID, desc string) *Match {
	// Try exact keyword match from owner's history
	tokens := tokenize(desc)
	for _, token := range tokens {
		var code string
		var gstRate float64
		err := l.db.QueryRow(ctx,
			`SELECT hsn_code, gst_rate FROM owner_hsn_mappings
			 WHERE owner_id = $1 AND item_keyword = $2
			 ORDER BY usage_count DESC LIMIT 1`,
			ownerID, token,
		).Scan(&code, &gstRate)
		if err == nil {
			return &Match{
				Entry: Entry{Code: code, Description: desc, GSTRate: gstRate},
				Score: 1.0,
			}
		}
	}
	return nil
}

func (l *Lookup) fromStatic(desc string) *Match {
	tokens := tokenize(desc)

	var bestMatch *Match
	var bestScore float64

	for _, entry := range commonCodes {
		score := matchScore(tokens, entry.Keywords)
		if score > bestScore {
			bestScore = score
			m := Match{Entry: entry, Score: score}
			bestMatch = &m
		}
	}

	if bestMatch != nil && bestMatch.Score >= 0.5 {
		return bestMatch
	}

	return nil
}

// matchScore returns a score (0-1) based on keyword overlap.
func matchScore(tokens, keywords []string) float64 {
	if len(tokens) == 0 || len(keywords) == 0 {
		return 0
	}

	matches := 0
	for _, t := range tokens {
		for _, kw := range keywords {
			if t == kw || strings.Contains(kw, t) || strings.Contains(t, kw) {
				matches++
				break
			}
		}
	}

	// Score based on fraction of keywords matched, weighted by token matches
	tokenScore := float64(matches) / float64(len(tokens))
	kwScore := float64(matches) / float64(len(keywords))

	return (tokenScore + kwScore) / 2
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	// Remove common noise words
	s = strings.NewReplacer(
		"of", "", "the", "", "and", "", "a", "", "an", "",
		"ka", "", "ke", "", "ki", "", "ko", "",
	).Replace(s)

	words := strings.Fields(s)
	result := make([]string, 0, len(words))
	for _, w := range words {
		w = strings.TrimSpace(w)
		if len(w) > 1 {
			result = append(result, w)
		}
	}
	return result
}
