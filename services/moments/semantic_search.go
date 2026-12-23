package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"modernc.org/sqlite"

	"lite-nas/shared/fileaccess"
)

const (
	e5Model         = "intfloat/multilingual-e5-small@ccc66d3bcd826f577e26b9a4072cc5fe3a7ad6a3"
	embeddingPython = "/usr/local/lib/lite-nas/moments/embedding-venv/bin/python3"
)

// embeddingSettings binds the selected model to its cache identity and input format.
func embeddingSettings(_ string) (string, int, string, string) {
	return e5Model, 384, "query: ", "passage: "
}

// semanticCandidate holds embedding source text for one visible physical image.
type semanticCandidate struct {
	path    string
	text    string
	hash    string
	lexical bool
}

// gallerySemanticCandidate holds the embedding source text for one visible gallery.
type gallerySemanticCandidate struct {
	id      string
	text    string
	hash    string
	lexical bool
}

// acquireSemanticSearch reserves space for candidate loading until the caller releases it.
func (s *galleryStore) acquireSemanticSearch(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case s.semanticSearchSlots <- struct{}{}:
		return nil
	}
}

// semanticGalleryIDs ranks visible gallery metadata with the existing local model.
// A failed or busy model leaves the caller's lexical results untouched.
func (c galleryController) semanticGalleryIDs(ctx context.Context, user string, input *listGalleryInput, queryVector *[]float32) ([]string, error) {
	if c.scans == nil || c.scans.places == nil {
		return nil, errors.New("semantic model unavailable")
	}
	if c.scans.hasActiveModelTask() {
		return nil, errors.New("background model task is active")
	}
	model := c.scans.places
	plan, err := model.searchEmbeddingPlan()
	if err != nil {
		return nil, err
	}
	if model.embeddingWorker == nil || model.embeddingWorker.rpc == nil {
		if _, err := os.Stat(model.embeddingScript); err != nil {
			return nil, err
		}
		if _, err := os.Stat(embeddingPython); err != nil {
			return nil, err
		}
	}
	if err := c.store.acquireSemanticSearch(ctx); err != nil {
		return nil, err
	}
	defer func() { <-c.store.semanticSearchSlots }()
	candidates, err := c.gallerySemanticCandidates(ctx, user, input)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	if len(candidates) > 10000 {
		return nil, errors.New("semantic search exceeds gallery limit")
	}
	sources := make([]semanticVectorSource, 0, len(candidates))
	for _, candidate := range candidates {
		sources = append(sources, semanticVectorSource{candidate.id, candidate.hash, candidate.lexical})
	}
	matches, incomplete, err := c.matchSemanticVectors(ctx, input, model, plan, queryVector, sources, true)
	if err != nil {
		return nil, err
	}
	if incomplete && input.SearchMode != "semantic" {
		return nil, errors.New("gallery vectors are still being generated")
	}
	input.semanticIncomplete = input.semanticIncomplete || incomplete
	return matches, nil
}

// gallerySemanticCandidates applies the gallery list's visibility and filters before embedding metadata.
func (c galleryController) gallerySemanticCandidates(ctx context.Context, user string, input *listGalleryInput, galleryID ...string) ([]gallerySemanticCandidate, error) {
	query := `SELECT g.id,g.name,g.description,COALESCE((SELECT group_concat(value,'; ') FROM
		(SELECT value FROM gallery_user_tags WHERE gallery_id=g.id ORDER BY value)), ''),
		COALESCE((SELECT group_concat(value,'; ') FROM gallery_text_translations WHERE gallery_id=g.id),'') || '; ' ||
		COALESCE((SELECT group_concat(tt.value,'; ') FROM gallery_user_tag_translations tt JOIN gallery_user_tags ut ON ut.id=tt.tag_id WHERE ut.gallery_id=g.id),'')
		FROM galleries g WHERE (g.owner_id=? OR g.visibility='PUBLIC' OR EXISTS
		(SELECT 1 FROM gallery_shares s WHERE s.gallery_id=g.id AND s.user_id=?))`
	args := []any{user, user}
	if len(galleryID) > 0 {
		query += ` AND g.id=?`
		args = append(args, galleryID[0])
	}
	for _, filter := range []struct {
		column string
		values []string
	}{
		{"g.type", input.Type}, {"g.visibility", input.Visibility}, {"g.owner_id", input.OwnerID},
	} {
		if len(filter.values) == 0 {
			continue
		}
		query += ` AND ` + filter.column + ` IN (` + strings.TrimSuffix(strings.Repeat("?,", len(filter.values)), ",") + `)`
		for _, value := range filter.values {
			args = append(args, value)
		}
	}
	if len(input.MediaType) > 0 {
		query += ` AND EXISTS (SELECT 1 FROM gallery_media m WHERE m.gallery_id=g.id AND m.media_type IN (` + strings.TrimSuffix(strings.Repeat("?,", len(input.MediaType)), ",") + `))`
		for _, value := range input.MediaType {
			args = append(args, value)
		}
	}
	if len(input.Location) > 0 {
		parts := make([]string, 0, len(input.Location))
		for _, value := range input.Location {
			parts = append(parts, `instr(t.search_key,?)>0`)
			args = append(args, searchKey(value))
		}
		query += ` AND EXISTS (SELECT 1 FROM gallery_media gm JOIN media_file_tags mt ON mt.path=gm.path JOIN tags t ON t.id=mt.tag_id WHERE gm.gallery_id=g.id AND t.category='LOCATION' AND (` + strings.Join(parts, " OR ") + `))`
	}
	rows, err := c.store.db.QueryContext(ctx, query+` ORDER BY g.id LIMIT 10001`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []gallerySemanticCandidate{}
	queryKey := searchKey(input.Q)
	latinKey := ukrainianLatinKey(input.Q)
	englishKey := searchKey(input.englishQ)
	for rows.Next() {
		var candidate gallerySemanticCandidate
		var name, description, tags, translated string
		if err := rows.Scan(&candidate.id, &name, &description, &tags, &translated); err != nil {
			return nil, err
		}
		fullText := "name: " + name + "; tags: " + tags + "; description: " + description
		candidate.text = boundedEmbeddingText("name: "+name, 230) +
			"; tags: " + boundedEmbeddingText(tags, 750) +
			"; description: " + boundedEmbeddingText(description, 850)
		key := searchKey(fullText)
		translatedKey := searchKey(translated)
		candidate.lexical = matchesSearchTerms(key, queryKey) || matchesSearchTerms(key, latinKey) ||
			matchesSearchTerms(translatedKey, queryKey)
		if input.englishQ != "" {
			candidate.lexical = candidate.lexical || matchesSearchTerms(key, englishKey) ||
				matchesSearchTerms(translatedKey, englishKey)
		}
		hash := sha256.Sum256([]byte(candidate.text))
		candidate.hash = hex.EncodeToString(hash[:])
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

// matchesSearchTerms checks each query word against one metadata search key.
func matchesSearchTerms(key, query string) bool {
	for _, term := range strings.Fields(query) {
		if !strings.Contains(key, term) {
			return false
		}
	}
	return true
}

// boundedEmbeddingText preserves complete UTF-8 characters within the worker's byte limit.
func boundedEmbeddingText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	var result strings.Builder
	for _, letter := range value {
		if result.Len()+len(string(letter)) > limit {
			break
		}
		result.WriteRune(letter)
	}
	return result.String()
}

// wantsSemanticSearch keeps single Latin words on the inexpensive text path.
func wantsSemanticSearch(query string) bool {
	if len(strings.Fields(query)) > 1 {
		return true
	}
	for _, letter := range query {
		if unicode.IsLetter(letter) && !unicode.In(letter, unicode.Latin) {
			return true
		}
	}
	return false
}

// semanticPaths ranks visible image paths by an optional local text model.
// An unavailable or busy model returns an error so callers retain lexical search.
func (c galleryController) semanticPaths(ctx context.Context, user string, input *listGalleryInput, queryVector *[]float32) ([]string, error) {
	if c.scans == nil || c.scans.places == nil {
		return nil, errors.New("semantic model unavailable")
	}
	if c.scans.hasActiveModelTask() {
		return nil, errors.New("background model task is active")
	}
	model := c.scans.places
	plan, err := model.searchEmbeddingPlan()
	if err != nil {
		return nil, err
	}
	if model.embeddingWorker == nil || model.embeddingWorker.rpc == nil {
		if _, err := os.Stat(model.embeddingScript); err != nil {
			return nil, err
		}
		if _, err := os.Stat(embeddingPython); err != nil {
			return nil, err
		}
	}
	if err := c.store.acquireSemanticSearch(ctx); err != nil {
		return nil, err
	}
	defer func() { <-c.store.semanticSearchSlots }()
	candidates, err := c.semanticCandidates(ctx, user, input)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	if len(candidates) > 10000 {
		return nil, errors.New("semantic search exceeds image limit")
	}
	sources := make([]semanticVectorSource, 0, len(candidates))
	for _, candidate := range candidates {
		sources = append(sources, semanticVectorSource{candidate.path, candidate.hash, candidate.lexical})
	}
	matches, incomplete, err := c.matchSemanticVectors(ctx, input, model, plan, queryVector, sources, false)
	if err != nil {
		return nil, err
	}
	if incomplete && input.SearchMode != "semantic" {
		return nil, errors.New("image vectors are still being generated")
	}
	input.semanticIncomplete = input.semanticIncomplete || incomplete
	return matches, nil
}

// semanticThreshold reads the model-specific calibration, or the provisional default.
func (c galleryController) semanticThreshold(ctx context.Context, input *listGalleryInput, model string) (float64, error) {
	if input.SearchMode != "semantic" {
		return -1, nil
	}
	if input.SearchThreshold != "" {
		value, err := strconv.ParseFloat(input.SearchThreshold, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < -1 || value > 1 {
			return 0, errors.New("invalid search threshold")
		}
		return value, nil
	}
	var threshold float64
	err := c.store.db.QueryRowContext(ctx, `SELECT threshold FROM search_calibration WHERE model=?`, model).Scan(&threshold)
	if errors.Is(err, sql.ErrNoRows) {
		return 0.75, nil
	}
	return threshold, err
}

// semanticQueryVector embeds a request's query once for gallery and photo ranking.
func semanticQueryVector(ctx context.Context, model *cityIndex, query string, cached *[]float32) ([]float32, error) {
	_, size, prefix, _ := embeddingSettings(model.embeddingModel)
	if len(*cached) == size {
		return *cached, nil
	}
	vectors, err := runConfiguredEmbeddingModel(ctx, model, size, []string{prefix + query})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, errors.New("semantic model returned an unexpected vector count")
	}
	*cached = vectors[0]
	return *cached, nil
}

// runConfiguredEmbeddingModel prefers the resident worker and keeps the
// one-shot path available when optional model startup failed.
func runConfiguredEmbeddingModel(ctx context.Context, model *cityIndex, size int, texts []string) ([][]float32, error) {
	if err := acquireSemanticModel(ctx, model); err != nil {
		return nil, err
	}
	defer model.embeddingMu.Unlock()
	if !model.permitsModel("VECTOR") {
		return nil, errAuxiliaryServiceDisabled
	}
	if model.embeddingWorker != nil {
		return model.embeddingWorker.embed(ctx, model.embeddingModel, texts, size)
	}
	return runEmbeddingModel(ctx, model.embeddingScript, model.embeddingModel, size, texts)
}

// acquireSemanticModel serializes one inference request without holding the model across a scan.
func acquireSemanticModel(ctx context.Context, model *cityIndex) error {
	deadline, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := deadline.Err(); err != nil {
			return err
		}
		if model.embeddingMu.TryLock() {
			return nil
		}
		select {
		case <-deadline.Done():
			return deadline.Err()
		case <-ticker.C:
		}
	}
}

// semanticVectorSource identifies a visible candidate and the text hash its vector must match.
type semanticVectorSource struct {
	Key     string `json:"key"`
	Hash    string `json:"hash"`
	Lexical bool   `json:"lexical"`
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("moments_vector_score", 2, semanticVectorScore)
}

// semanticVectorScore computes the float32 dot product of a stored vector and a
// validated query vector. NULL marks malformed stored vectors as unavailable.
func semanticVectorScore(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	stored, ok := args[0].([]byte)
	query, queryOK := args[1].([]byte)
	if !ok || !queryOK || len(stored) != len(query) || len(stored)%4 != 0 || !validEmbeddingDimensions(len(query)/4) {
		return nil, nil
	}
	var score float32
	var squaredNorm float64
	for offset := 0; offset < len(stored); offset += 4 {
		value := math.Float32frombits(binary.LittleEndian.Uint32(stored[offset:]))
		queryValue := math.Float32frombits(binary.LittleEndian.Uint32(query[offset:]))
		score += value * queryValue
		squaredNorm += float64(value) * float64(value)
	}
	if math.IsNaN(squaredNorm) || math.Abs(squaredNorm-1) > 0.001 {
		return nil, nil
	}
	return float64(score), nil
}

// matchSemanticVectors asks SQLite to score in place and return ranked keys.
// Missing scores are returned so callers can distinguish partial indexing from weak matches.
func (c galleryController) matchSemanticVectors(ctx context.Context, input *listGalleryInput, model *cityIndex, plan embeddingPlan, queryVector *[]float32, sources []semanticVectorSource, gallery bool) ([]string, bool, error) {
	threshold, err := c.semanticThreshold(ctx, input, model.embeddingModel)
	if err != nil {
		return nil, false, err
	}
	query := input.Q
	hybrid := input.SearchMode != "semantic"
	if input.SearchMode == "" && input.englishQ != "" {
		query = input.englishQ
	}
	vector, err := semanticQueryVector(ctx, model, query, queryVector)
	if err != nil {
		return nil, false, fmt.Errorf("semantic model failed: %w", err)
	}
	candidates, err := json.Marshal(sources)
	if err != nil {
		return nil, false, err
	}
	join := "media_embeddings e ON e.path=source.value->>'key'"
	if gallery {
		join = "gallery_embeddings e ON e.gallery_id=source.value->>'key'"
	}
	// Materialize scores so filtering and sorting reuse each dot product.
	rows, err := c.store.db.QueryContext(ctx, `WITH scored AS MATERIALIZED (
		SELECT source.value->>'key' AS key, source.value->>'lexical' AS lexical,
			moments_vector_score(e.vector, ?) AS score
		FROM json_each(?) source
		LEFT JOIN `+join+` AND e.model=? AND e.text_hash=source.value->>'hash'
	)
	SELECT key, score FROM scored WHERE score IS NULL OR ? OR score >= ?
	ORDER BY CASE WHEN ? THEN lexical ELSE 0 END DESC, score DESC, key`,
		encodeVector(vector), string(candidates), plan.modelID, hybrid, threshold, hybrid)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	matches := []string{}
	incomplete := false
	for rows.Next() {
		var key string
		var score sql.NullFloat64
		if err := rows.Scan(&key, &score); err != nil {
			return nil, false, err
		}
		if score.Valid {
			matches = append(matches, key)
		} else {
			incomplete = true
		}
	}
	return matches, incomplete, rows.Err()
}

// semanticCandidates collects only files in galleries visible to the caller.
func (c galleryController) semanticCandidates(ctx context.Context, user string, input *listGalleryInput, galleryID ...string) ([]semanticCandidate, error) {
	query := `SELECT DISTINCT gm.path,COALESCE(mc.caption,''),COALESCE((SELECT group_concat(ct.search_key,'; ') FROM media_caption_translations ct WHERE ct.path=gm.path),'') FROM gallery_media gm JOIN galleries g ON g.id=gm.gallery_id
		LEFT JOIN media_captions mc ON mc.path=gm.path WHERE gm.media_type IN ('IMAGE','LIVE_PHOTO') AND
		(g.owner_id=? OR g.visibility='PUBLIC' OR EXISTS (SELECT 1 FROM gallery_shares s WHERE s.gallery_id=g.id AND s.user_id=?))`
	args := []any{user, user}
	if len(galleryID) > 0 {
		query += ` AND gm.gallery_id=?`
		args = append(args, galleryID[0])
	}
	for _, filter := range []struct {
		column string
		values []string
	}{{"g.type", input.Type}, {"g.visibility", input.Visibility}, {"g.owner_id", input.OwnerID}, {"gm.media_type", input.MediaType}} {
		if len(filter.values) == 0 {
			continue
		}
		query += ` AND ` + filter.column + ` IN (` + strings.TrimSuffix(strings.Repeat("?,", len(filter.values)), ",") + `)`
		for _, value := range filter.values {
			args = append(args, value)
		}
	}
	if len(input.Location) > 0 {
		parts := make([]string, 0, len(input.Location))
		for _, value := range input.Location {
			parts = append(parts, `instr(t.search_key,?)>0`)
			args = append(args, searchKey(value))
		}
		query += ` AND EXISTS (SELECT 1 FROM media_file_tags mt JOIN tags t ON t.id=mt.tag_id
			WHERE mt.path=gm.path AND t.category='LOCATION' AND (` + strings.Join(parts, " OR ") + `))`
	}
	rows, err := c.store.db.QueryContext(ctx, query+` ORDER BY gm.path LIMIT 10001`, args...)
	if err != nil {
		return nil, err
	}
	candidates := []semanticCandidate{}
	translatedKeys := []string{}
	for rows.Next() {
		var candidate semanticCandidate
		var caption, translatedKey string
		if err := rows.Scan(&candidate.path, &caption, &translatedKey); err != nil {
			_ = rows.Close()
			return nil, err
		}
		candidate.text = caption
		candidates = append(candidates, candidate)
		translatedKeys = append(translatedKeys, translatedKey)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	queryKey := searchKey(input.Q)
	englishKey := searchKey(input.englishQ)
	for index := range candidates {
		candidate := &candidates[index]
		tags, err := c.store.db.QueryContext(ctx, `SELECT category,value FROM (
			SELECT t.category,t.value FROM media_file_tags mt JOIN tags t ON t.id=mt.tag_id WHERE mt.path=?
			UNION ALL SELECT 'PERSON',value FROM media_person_tags WHERE path=?
		) ORDER BY category,value`, candidate.path, candidate.path)
		if err != nil {
			return nil, err
		}
		for tags.Next() {
			var category, value string
			if err := tags.Scan(&category, &value); err != nil {
				_ = tags.Close()
				return nil, err
			}
			part := "; " + category + ": " + value
			if len(candidate.text)+len(part) <= 1900 {
				candidate.text += part
			}
		}
		err = tags.Err()
		_ = tags.Close()
		if err != nil {
			return nil, err
		}
		if candidate.text == "" {
			candidate.text = "image"
		}
		key := searchKey(candidate.text)
		candidate.lexical = matchesSearchTerms(key, queryKey) || matchesSearchTerms(translatedKeys[index], queryKey)
		if input.englishQ != "" {
			candidate.lexical = candidate.lexical || matchesSearchTerms(key, englishKey) ||
				matchesSearchTerms(translatedKeys[index], englishKey)
		}
		hash := sha256.Sum256([]byte(candidate.text))
		candidate.hash = hex.EncodeToString(hash[:])
	}
	return candidates, nil
}

// runEmbeddingModel invokes a separate, confined process for one request.
func runEmbeddingModel(ctx context.Context, script, modelName string, size int, texts []string) ([][]float32, error) {
	if fileaccess.ValidateHostPath(script) != nil || !validLocalEmbeddingInput(modelName, texts) {
		return nil, errInvalidAIInput
	}
	request, err := json.Marshal(struct {
		Texts []string `json:"texts"`
		Model string   `json:"model"`
	}{Texts: texts, Model: modelName})
	if err != nil {
		return nil, err
	}
	modelCtx, cancel := context.WithTimeout(ctx, 300*time.Second)
	defer cancel()
	command := exec.CommandContext(modelCtx, embeddingPython, "-u", script)
	command.Stdin = bytes.NewReader(append(request, '\n'))
	command.Stderr = os.Stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("embedding worker failed: %w", err)
	}
	if len(output) > 48<<20 {
		return nil, errors.New("embedding worker output too large")
	}
	return decodeEmbeddingReply(output, len(texts), size)
}

// decodeEmbeddingReply validates one response and its fixed-width normalized vectors.
func decodeEmbeddingReply(output []byte, count, size int) ([][]float32, error) {
	var response embeddingReply
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, errInvalidAIReply
	}
	return response.vectors(count, size)
}

// vectors verifies the reply count and each encoded vector before conversion.
func (reply embeddingReply) vectors(count, size int) ([][]float32, error) {
	if !validEmbeddingDimensions(size) || count < 1 || reply.Error != "" || len(reply.Vectors) != count {
		return nil, errInvalidAIReply
	}
	vectors := make([][]float32, count)
	for index, encoded := range reply.Vectors {
		if len(encoded) != base64.StdEncoding.EncodedLen(4*size) {
			return nil, errInvalidAIReply
		}
		blob, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil {
			return nil, errInvalidAIReply
		}
		vector := decodeVector(blob, size)
		if !validEmbeddingVector(vector, size) {
			return nil, errInvalidAIReply
		}
		vectors[index] = vector
	}
	return vectors, nil
}

// validEmbeddingDimensions prevents unbounded vector arithmetic and serialization.
func validEmbeddingDimensions(size int) bool {
	return size > 0 && size <= 3072
}

// validEmbeddingVector checks dimensions, finite coordinates, and unit normalization.
func validEmbeddingVector(vector []float32, size int) bool {
	if !validEmbeddingDimensions(size) || len(vector) != size {
		return false
	}
	var squaredNorm float64
	for _, value := range vector {
		coordinate := float64(value)
		if math.IsNaN(coordinate) || math.IsInf(coordinate, 0) {
			return false
		}
		squaredNorm += coordinate * coordinate
	}
	return math.Abs(squaredNorm-1) <= 0.001
}

// encodeVector stores fixed-width little-endian values in SQLite.
func encodeVector(vector []float32) []byte {
	blob := make([]byte, 4*len(vector))
	for index, value := range vector {
		binary.LittleEndian.PutUint32(blob[index*4:], math.Float32bits(value))
	}
	return blob
}

// decodeVector rejects wrong shapes and nonfinite model output.
func decodeVector(blob []byte, size int) []float32 {
	if len(blob) != 4*size {
		return nil
	}
	vector := make([]float32, size)
	for index := range vector {
		value := math.Float32frombits(binary.LittleEndian.Uint32(blob[index*4:]))
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return nil
		}
		vector[index] = value
	}
	return vector
}

// embeddingPlan binds cached and fresh vectors to the configured local model.
type embeddingPlan struct {
	modelID        string
	size           int
	documentPrefix string
}

func (places *cityIndex) searchEmbeddingPlan() (embeddingPlan, error) {
	if places == nil || !places.permitsModel("VECTOR") || places.embeddingScript == "" {
		return embeddingPlan{}, errAuxiliaryServiceDisabled
	}
	id, size, _, prefix := embeddingSettings(places.embeddingModel)
	return embeddingPlan{modelID: id, size: size, documentPrefix: prefix}, nil
}
