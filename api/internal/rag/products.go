package rag

import (
	_ "embed"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed products.json
var productsJSON string

type Product struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Tags        []string `json:"tags"`
	Sizes       []string `json:"sizes"`
	Price       string   `json:"price"`
	Link        string   `json:"link"`
	Description string   `json:"description"`
	Features    []string `json:"features"`
}

var (
	loadOnce sync.Once
	products []Product
	loadErr  error
)

func loadCatalog() ([]Product, error) {
	loadOnce.Do(func() {
		loadErr = json.Unmarshal([]byte(productsJSON), &products)
	})
	return products, loadErr
}

var tokenRE = regexp.MustCompile(`[^a-z0-9]+`)

func tokenize(s string) []string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return nil
	}
	parts := tokenRE.Split(s, -1)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func productDocTokens(p Product) map[string]struct{} {
	doc := strings.Join([]string{
		p.Name,
		p.Category,
		p.Description,
		p.Price,
		strings.Join(p.Tags, " "),
		strings.Join(p.Features, " "),
		strings.Join(p.Sizes, " "),
	}, " ")
	toks := tokenize(doc)
	set := make(map[string]struct{}, len(toks))
	for _, t := range toks {
		set[t] = struct{}{}
	}
	return set
}

func resolvedProductLink(p Product) string {
	// Prefer real catalog URLs when present.
	link := strings.TrimSpace(p.Link)
	if link != "" && !strings.Contains(strings.ToLower(link), "fitloop.example") {
		return link
	}

	base := strings.TrimSpace(os.Getenv("FITLOOP_PRODUCTS_BASE_URL"))
	base = strings.TrimRight(base, "/")
	if base != "" && strings.TrimSpace(p.ID) != "" {
		return base + "/" + strings.TrimSpace(p.ID)
	}

	// Fall back to dashboard product pages for demos.
	if strings.TrimSpace(p.ID) == "" {
		return link
	}
	dash := strings.TrimSpace(os.Getenv("DASHBOARD_URL"))
	dash = strings.TrimRight(dash, "/")
	if dash != "" {
		return dash + "/products/" + strings.TrimSpace(p.ID)
	}

	return link
}

// ListProducts returns the embedded catalog.
func ListProducts() []Product {
	catalog, err := loadCatalog()
	if err != nil {
		return []Product{}
	}
	return catalog
}

// GetProductByID returns a product from the embedded catalog.
func GetProductByID(id string) (Product, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Product{}, false
	}
	for _, p := range ListProducts() {
		if p.ID == id {
			return p, true
		}
	}
	return Product{}, false
}

// RetrieveProductSnippets returns up to k relevant product snippets for a query.
func RetrieveProductSnippets(query string, k int) []string {
	if k <= 0 {
		return nil
	}
	catalog, err := loadCatalog()
	if err != nil || len(catalog) == 0 {
		return nil
	}

	qToks := tokenize(query)
	if len(qToks) == 0 {
		return nil
	}

	type scored struct {
		p     Product
		score int
	}
	scoredList := make([]scored, 0, len(catalog))
	for _, p := range catalog {
		// Weight name/tags/category higher than free text.
		nameSet := make(map[string]struct{})
		for _, t := range tokenize(p.Name) {
			nameSet[t] = struct{}{}
		}
		catSet := make(map[string]struct{})
		for _, t := range tokenize(p.Category) {
			catSet[t] = struct{}{}
		}
		tagSet := make(map[string]struct{})
		for _, t := range tokenize(strings.Join(p.Tags, " ")) {
			tagSet[t] = struct{}{}
		}
		descSet := productDocTokens(p)
		score := 0
		for _, t := range qToks {
			if _, ok := nameSet[t]; ok {
				score += 3
			} else if _, ok := catSet[t]; ok {
				score += 2
			} else if _, ok := tagSet[t]; ok {
				score += 2
			} else if _, ok := descSet[t]; ok {
				score += 1
			}
		}

		// Small keyword boosts.
		q := strings.ToLower(query)
		if strings.Contains(q, "shoe") || strings.Contains(q, "trainer") {
			if strings.Contains(strings.ToLower(p.Category), "foot") {
				score += 3
			}
		}
		if strings.Contains(q, "activewear") || strings.Contains(q, "leggings") || strings.Contains(q, "hoodie") || strings.Contains(q, "shorts") {
			if strings.Contains(strings.ToLower(p.Category), "active") {
				score += 3
			}
		}
		if strings.Contains(q, "latest") || strings.Contains(q, "new") {
			for _, tag := range p.Tags {
				if strings.Contains(strings.ToLower(tag), "new") {
					score += 1
				}
			}
		}

		if score > 0 {
			scoredList = append(scoredList, scored{p: p, score: score})
		}
	}

	sort.Slice(scoredList, func(i, j int) bool {
		if scoredList[i].score == scoredList[j].score {
			return scoredList[i].p.Name < scoredList[j].p.Name
		}
		return scoredList[i].score > scoredList[j].score
	})

	if len(scoredList) > k {
		scoredList = scoredList[:k]
	}

	out := make([]string, 0, len(scoredList))
	for _, s := range scoredList {
		p := s.p
		link := resolvedProductLink(p)
		snippet := strings.Join([]string{
			"Product: " + p.Name,
			"Category: " + p.Category,
			"Price: " + p.Price,
			"Sizes: " + strings.Join(p.Sizes, ", "),
			// Keep URL on its own line for easy copying.
			link,
			"Why: " + p.Description,
			"Features: " + strings.Join(p.Features, ", "),
		}, "\n")
		out = append(out, snippet)
	}
	return out
}
