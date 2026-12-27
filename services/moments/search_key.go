package main

import (
	"database/sql/driver"
	"errors"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"
)

// galleryLiteralPredicate searches gallery fields and the metadata of its media.
const galleryLiteralPredicate = `moments_search_match(
	g.name || char(10) || g.description || char(10) ||
	COALESCE((SELECT group_concat(value, char(10)) FROM gallery_text_translations WHERE gallery_id=g.id),'') || char(10) ||
	COALESCE((SELECT group_concat(value, char(10)) FROM gallery_user_tags WHERE gallery_id=g.id),'') || char(10) ||
	COALESCE((SELECT group_concat(tt.value, char(10)) FROM gallery_user_tag_translations tt JOIN gallery_user_tags ut ON ut.id=tt.tag_id WHERE ut.gallery_id=g.id),'') || char(10) ||
	COALESCE((SELECT group_concat(t.value, char(10)) FROM gallery_media gm JOIN media_file_tags mt ON mt.path=gm.path JOIN tags t ON t.id=mt.tag_id WHERE gm.gallery_id=g.id),'') || char(10) ||
	COALESCE((SELECT group_concat(pt.value, char(10)) FROM gallery_media gm JOIN media_person_tags pt ON pt.path=gm.path WHERE gm.gallery_id=g.id),'') || char(10) ||
	COALESCE((SELECT group_concat(mc.caption, char(10)) FROM gallery_media gm JOIN media_captions mc ON mc.path=gm.path WHERE gm.gallery_id=g.id),'') || char(10) ||
	COALESCE((SELECT group_concat(ct.caption, char(10)) FROM gallery_media gm JOIN media_caption_translations ct ON ct.path=gm.path WHERE gm.gallery_id=g.id),''),?)=1`

// mediaLiteralPredicate restricts a photo match to that photo's own metadata.
const mediaLiteralPredicate = `moments_search_match(
	COALESCE(mc.caption,'') || char(10) ||
	COALESCE((SELECT group_concat(ct.caption, char(10)) FROM media_caption_translations ct WHERE ct.path=gm.path),'') || char(10) ||
	COALESCE((SELECT group_concat(t.value, char(10)) FROM media_file_tags mt JOIN tags t ON t.id=mt.tag_id WHERE mt.path=gm.path),'') || char(10) ||
	COALESCE((SELECT group_concat(pt.value, char(10)) FROM media_person_tags pt WHERE pt.path=gm.path),''),?)=1`

func init() {
	if err := sqlite.RegisterDeterministicScalarFunction("moments_search_match", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, textOK := args[0].(string)
		query, queryOK := args[1].(string)
		if !textOK || !queryOK {
			return nil, errors.New("search arguments must be text")
		}
		if matchesLiteralSearch(text, query) {
			return int64(1), nil
		}
		return int64(0), nil
	}); err != nil {
		panic(err)
	}
}

// matchesLiteralSearch counts distinct normalized query words across all supplied fields.
func matchesLiteralSearch(text, query string) bool {
	words := strings.Fields(searchKey(query))
	if len(words) == 0 {
		return false
	}
	unique := make(map[string]struct{}, len(words))
	for _, word := range words {
		unique[word] = struct{}{}
	}
	required := 1
	switch n := len(unique); {
	case n >= 3 && n <= 5:
		required = 2
	case n >= 6 && n <= 8:
		required = 4
	case n > 8:
		required = (n + 1) / 2
	}
	key := searchKey(text)
	matches := 0
	for word := range unique {
		if strings.Contains(key, word) {
			matches++
			if matches >= required {
				return true
			}
		}
	}
	return false
}

var searchVariantReplacer = strings.NewReplacer("æ", "ae", "œ", "oe", "ø", "o", "ð", "d", "þ", "th", "ł", "l", "ß", "ss")

// searchKey folds accents and common Latin spelling variants for place and tag lookup.
func searchKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = searchVariantReplacer.Replace(value)
	var result strings.Builder
	for _, char := range norm.NFD.String(value) {
		if !unicode.Is(unicode.Mn, char) {
			result.WriteRune(char)
		}
	}
	return norm.NFC.String(result.String())
}

// ukrainianLatinKey matches Ukrainian spellings against Latin gallery metadata.
func ukrainianLatinKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer(
		"а", "a", "б", "b", "в", "v", "г", "h", "ґ", "g", "д", "d", "е", "e", "є", "ye",
		"ж", "zh", "з", "z", "и", "y", "і", "i", "ї", "yi", "й", "i", "к", "k", "л", "l",
		"м", "m", "н", "n", "о", "o", "п", "p", "р", "r", "с", "s", "т", "t", "у", "u",
		"ф", "f", "х", "kh", "ц", "ts", "ч", "ch", "ш", "sh", "щ", "shch", "ь", "",
		"ю", "yu", "я", "ya", "’", "", "'", "",
	).Replace(value)
	return searchKey(value)
}
