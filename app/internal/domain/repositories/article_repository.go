package repositories

import (
	"context"
	"encoding/json"
	errs "errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"app/internal/domain/entities"
	"app/internal/infra/database"
	"app/internal/pkg/errors"
	"app/internal/pkg/logger"
)

// ArticleRepository implements ArticleRepository interface
type ArticleRepository struct {
	db *database.Postgres
}

// NewArticleRepository creates a new article repository
func NewArticleRepository(db *database.Postgres) *ArticleRepository {
	return &ArticleRepository{db: db}
}

func (r *ArticleRepository) Create(ctx context.Context, article *entities.Article) (*uuid.UUID, error) {
	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO articles (tag, media, published_at, updated_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`

	var id uuid.UUID
	err = tx.QueryRow(ctx, query,
		article.Tag,
		article.Media,
		article.PublishedAt,
		article.UpdatedAt,
	).Scan(&id)

	if err != nil {
		logger.Error("jj", zap.Error(err))
		return nil, fmt.Errorf("failed to create article: %w", err)
	}

	// Create locales
	for _, locale := range article.Translations {
		localeQuery := `
			INSERT INTO article_locale (article_id, editor_id, locale, title, slug, description, content, published_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id
		`
		err = tx.QueryRow(ctx, localeQuery,
			id,
			locale.EditorID,
			locale.Locale,
			locale.Title,
			locale.Slug,
			locale.Description,
			locale.Content,
			locale.PublishedAt,
			locale.UpdatedAt,
		).Scan(&locale.ID)

		if err != nil {
			logger.Error("jjT", zap.Error(err))
			return nil, fmt.Errorf("failed to create article locale: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &id, nil
}

// Update saves modifications to the article and updates nested associations
func (r *ArticleRepository) Update(ctx context.Context, article *entities.Article) error {
	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Update primary article fields
	articleQuery := `
		UPDATE articles
		SET tag = $1, media = $2, updated_at = $3
		WHERE id = $4
	`
	_, err = tx.Exec(ctx, articleQuery,
		article.Tag,
		article.Media,
		article.UpdatedAt,
		article.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update article core attributes: %w", err)
	}

	// 2. Sync Categories (Many-to-Many join table) if categories were patched
	if article.Categories != nil {
		// Delete existing associations
		deleteQuery := `DELETE FROM article_categories WHERE article_id = $1`
		if _, err := tx.Exec(ctx, deleteQuery, article.ID); err != nil {
			return fmt.Errorf("failed to clear existing article categories: %w", err)
		}

		// Insert updated associations
		if len(article.Categories) > 0 {
			categoryQuery := `
				INSERT INTO article_categories (article_id, category_id)
				VALUES ($1, $2)
			`
			for _, cat := range article.Categories {
				if _, err := tx.Exec(ctx, categoryQuery, article.ID, cat.ID); err != nil {
					return fmt.Errorf("failed to associate category %s: %w", cat.ID, err)
				}
			}
		}
	}

	// 3. Upsert translations (Article Locales)
	for _, translation := range article.Translations {
		if translation.ID == uuid.Nil {
			// Insert new translation created during patch
			insertLocaleQuery := `
				INSERT INTO article_locale (
					article_id, editor_id, locale, title, slug, description, content, published_at, updated_at
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				RETURNING id
			`
			err = tx.QueryRow(ctx, insertLocaleQuery,
				article.ID,
				translation.EditorID,
				translation.Locale,
				translation.Title,
				translation.Slug,
				translation.Description,
				translation.Content,
				translation.PublishedAt,
				translation.UpdatedAt,
			).Scan(&translation.ID)

			if err != nil {
				return fmt.Errorf("failed to insert new translation: %w", err)
			}
		} else {
			// Update existing translation
			updateLocaleQuery := `
				UPDATE article_locale
				SET editor_id = $1,
				    title = $2,
				    slug = $3,
				    description = $4,
				    content = $5,
				    updated_at = $6
				WHERE id = $7 AND article_id = $8
			`
			_, err = tx.Exec(ctx, updateLocaleQuery,
				translation.EditorID,
				translation.Title,
				translation.Slug,
				translation.Description,
				translation.Content,
				translation.UpdatedAt,
				translation.ID,
				article.ID,
			)
			if err != nil {
				return fmt.Errorf("failed to update translation %s: %w", translation.ID, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (r *ArticleRepository) FindByID(ctx context.Context, id uuid.UUID) (*entities.Article, error) {
	query := `
		SELECT id, tag, media, published_at, updated_at
		FROM articles WHERE id = $1
	`
	article := &entities.Article{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&article.ID,
		&article.Tag,
		&article.Media,
		&article.PublishedAt,
		&article.UpdatedAt,
	)

	if err == pgx.ErrNoRows {
		return nil, errors.ErrResourceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to find article by ID: %w", err)
	}

	// Load locales
	article.Translations, err = r.FindLocalesByArticleID(ctx, article.ID)
	if err != nil {
		return nil, err
	}

	return article, nil
}

func (r *ArticleRepository) FindArticleByID(ctx context.Context, id uuid.UUID) (*entities.Article, error) {
	query := `
		SELECT 
			a.id, 
			a.tag, 
			a.media, 
			al.id,
			al.article_id,
			al.locale,
			al.title,
			al.slug,
			al.description,
			al.content,
			al.published_at, 
			al.updated_at
		FROM articles a
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE a.id = $1
	`

	rows, err := r.db.Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find article by ID: %w", err)
	}
	defer rows.Close()

	var article *entities.Article

	for rows.Next() {
		var (
			articleID  uuid.UUID
			tag        string
			media      map[string]any
			localeItem entities.ArticleLocale
		)

		err := rows.Scan(
			&articleID,
			&tag,
			&media,
			&localeItem.ID,
			&localeItem.ArticleID,
			&localeItem.Locale,
			&localeItem.Title,
			&localeItem.Slug,
			&localeItem.Description,
			&localeItem.Content,
			&localeItem.PublishedAt,
			&localeItem.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article row: %w", err)
		}

		if article == nil {
			article = &entities.Article{
				ID:           articleID,
				Tag:          tag,
				Media:        media,
				PublishedAt:  localeItem.PublishedAt,
				UpdatedAt:    localeItem.UpdatedAt,
				Translations: []*entities.ArticleLocale{},
			}
		}

		article.Translations = append(article.Translations, &localeItem)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}

	if article == nil {
		return nil, errors.ErrResourceNotFound
	}

	return article, nil
}

func (r *ArticleRepository) FindArticleLocales(ctx context.Context, id uuid.UUID) (*entities.Article, error) {
	query := `
		SELECT 
			a.id, 
			a.tag, 
			al.id,
			al.article_id,
			al.locale,
			al.title,
			al.slug
		FROM articles a
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE a.id = $1
	`

	rows, err := r.db.Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("failed to find article by ID: %w", err)
	}
	defer rows.Close()

	var article *entities.Article

	for rows.Next() {
		var (
			articleID  uuid.UUID
			tag        string
			localeItem entities.ArticleLocale
		)

		err := rows.Scan(
			&articleID,
			&tag,
			&localeItem.ID,
			&localeItem.ArticleID,
			&localeItem.Locale,
			&localeItem.Title,
			&localeItem.Slug,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article row: %w", err)
		}

		if article == nil {
			article = &entities.Article{
				ID:           articleID,
				Tag:          tag,
				Translations: []*entities.ArticleLocale{},
			}
		}

		article.Translations = append(article.Translations, &localeItem)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}

	if article == nil {
		return nil, errors.ErrResourceNotFound
	}

	return article, nil
}

func (r *ArticleRepository) FindBySlug(ctx context.Context, slug string) (*entities.Story, error) {
	query := `
		SELECT 
			a.id, 
			a.tag, 
			a.media, 
			al.article_id,
			al.editor_id,
			al.locale,
			al.title, 
			al.slug, 
			al.description, 
			al.content,
			al.published_at, 
			al.updated_at
		FROM articles a
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE al.slug = $1
	`

	story := &entities.Story{}
	err := r.db.QueryRow(ctx, query, slug).Scan(
		&story.ID,
		&story.Tag,
		&story.Media,
		&story.ArticleID,
		&story.EditorID,
		&story.Locale,
		&story.Title,
		&story.Slug,
		&story.Description,
		&story.Content,
		&story.PublishedAt,
		&story.UpdatedAt,
	)

	if errs.Is(err, pgx.ErrNoRows) {
		return nil, errors.ErrResourceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to find story by slug: %w", err)
	}

	return story, nil
}

func (r *ArticleRepository) FindByTag(ctx context.Context, tag string) ([]*entities.Article, error) {
	query := `
		SELECT id, tag, media, published_at, updated_at
		FROM articles WHERE tag = $1
	`
	rows, err := r.db.Query(ctx, query, tag)
	if err != nil {
		return nil, fmt.Errorf("failed to find articles by tag: %w", err)
	}
	defer rows.Close()

	var articles []*entities.Article
	for rows.Next() {
		article := &entities.Article{}
		err := rows.Scan(
			&article.ID,
			&article.Tag,
			&article.Media,
			&article.PublishedAt,
			&article.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article: %w", err)
		}
		articles = append(articles, article)
	}

	return articles, nil
}

func (r *ArticleRepository) FindByCategory(ctx context.Context, categoryID uuid.UUID) ([]*entities.Article, error) {
	query := `
		SELECT DISTINCT a.id, a.tag, a.media, a.published_at, a.updated_at
		FROM articles a
		INNER JOIN article_category ac ON a.id = ac.article_id
		WHERE ac.category_id = $1
	`
	rows, err := r.db.Query(ctx, query, categoryID)
	if err != nil {
		return nil, fmt.Errorf("failed to find articles by category: %w", err)
	}
	defer rows.Close()

	var articles []*entities.Article
	for rows.Next() {
		article := &entities.Article{}
		err := rows.Scan(
			&article.ID,
			&article.Tag,
			&article.Media,
			&article.PublishedAt,
			&article.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article: %w", err)
		}
		articles = append(articles, article)
	}

	return articles, nil
}

func (r *ArticleRepository) UpdateArticle(ctx context.Context, article *entities.Article) error {
	query := `
		UPDATE articles 
		SET tag = $2, media = $3, updated_at = $4
		WHERE id = $1
	`
	err := r.db.Exec(ctx, query,
		article.ID,
		article.Tag,
		article.Media,
		article.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to update article: %w", err)
	}
	return nil
}

func (r *ArticleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM articles WHERE id = $1`
	err := r.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete article: %w", err)
	}
	return nil
}

func (r *ArticleRepository) List(ctx context.Context, lang string, limit, offset int) ([]*entities.Article, error) {
	// If lang is provided, filter by locale; otherwise, return all locales.
	query := `
		SELECT 
			a.id, 
			a.tag, 
			a.media, 
			al.id,
			al.article_id,
			al.locale,
			al.title,
			al.slug,
			al.description,
			al.published_at, 
			al.updated_at
		FROM articles a
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE ($1 = '' OR al.locale = $1)
		ORDER BY al.published_at DESC 
		LIMIT $2 OFFSET $3
	`

	rows, err := r.db.Query(ctx, query, lang, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list articles: %w", err)
	}
	defer rows.Close()

	articleMap := make(map[uuid.UUID]*entities.Article)
	var orderedIDs []uuid.UUID

	for rows.Next() {
		var (
			articleID  uuid.UUID
			tag        string
			media      map[string]any
			localeItem entities.ArticleLocale
		)

		err := rows.Scan(
			&articleID,
			&tag,
			&media,
			&localeItem.ID,
			&localeItem.ArticleID,
			&localeItem.Locale,
			&localeItem.Title,
			&localeItem.Slug,
			&localeItem.Description,
			&localeItem.PublishedAt,
			&localeItem.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article row: %w", err)
		}

		article, exists := articleMap[articleID]
		if !exists {
			article = &entities.Article{
				ID:           articleID,
				Tag:          tag,
				Media:        media,
				PublishedAt:  localeItem.PublishedAt,
				UpdatedAt:    localeItem.UpdatedAt,
				Translations: []*entities.ArticleLocale{},
			}
			articleMap[articleID] = article
			orderedIDs = append(orderedIDs, articleID)
		}

		article.Translations = append(article.Translations, &localeItem)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}

	articles := make([]*entities.Article, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		articles = append(articles, articleMap[id])
	}

	return articles, nil
}

func (r *ArticleRepository) ListStories(ctx context.Context, lan entities.Locale, limit, offset int) ([]*entities.Story, error) {
	query := `
        WITH ranked_articles AS (
			SELECT 
				a.id As article_id, 
				a.tag, 
				a.media, 
				al.id,
				al.published_at, 
				al.updated_at,
				al.title,
				al.slug,
				al.description,
				al.content,
				al.locale,
				/* Number each article in chronological order (newest first) */
				ROW_NUMBER() OVER (ORDER BY al.published_at DESC) AS row_num
			FROM articles a
			INNER JOIN article_locale al ON a.id = al.article_id
			WHERE al.locale = $1
		)
		SELECT 
			ra.article_id, 
			ra.tag, 
			ra.media, 
			ra.id,
			ra.published_at, 
			ra.updated_at, 
			ra.title, 
			ra.slug, 
			ra.description, 
			ra.content,
			ra.locale,
			/* Subquery to fetch and aggregate categories into a JSON array */
			(
				SELECT COALESCE(
					json_agg(
						json_build_object(
							'id', c.id,
							'name', cl.name,
							'slug', cl.slug,
							'locale', cl.locale
						)
					), 
					'[]'::json
				)
				FROM article_category ac
				INNER JOIN categories c ON ac.category_id = c.id
				INNER JOIN category_locale cl ON c.id = cl.category_id
				WHERE ac.article_id = ra.article_id 
				AND cl.locale = $1
			) AS categories
		FROM ranked_articles ra
		/* Include everything from last 24h, or top 24 newest overall */
		WHERE ra.published_at >= NOW() - INTERVAL '24 hours' 
		OR ra.row_num <= 24
		ORDER BY ra.published_at DESC;
    `
	rows, err := r.db.Query(ctx, query, lan)
	if err != nil {
		return nil, fmt.Errorf("failed to list articles: %w", err)
	}
	defer rows.Close()

	var articles []*entities.Story
	for rows.Next() {
		article := &entities.Story{}

		// Scan both base article fields and localized fields
		err := rows.Scan(
			&article.ArticleID,
			&article.Tag,
			&article.Media,
			&article.ID,
			&article.PublishedAt,
			&article.UpdatedAt,
			&article.Title,       // Added from article_locale
			&article.Slug,        // Added from article_locale
			&article.Description, // Added from article_locale
			&article.Content,     // Added from article_locale
			&article.Locale,
			&article.Categories,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article: %w", err)
		}
		articles = append(articles, article)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return articles, nil
}

func (r *ArticleRepository) Search(ctx context.Context, query string, limit, offset int) ([]*entities.Article, error) {
	searchQuery := `
		SELECT DISTINCT a.id, a.tag, a.media, a.published_at, a.updated_at
		FROM articles a
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE al.title ILIKE $1 OR al.description ILIKE $1
		ORDER BY a.published_at DESC
	`
	searchPattern := "%" + query + "%"
	rows, err := r.db.Query(ctx, searchQuery, searchPattern)
	if err != nil {
		return nil, fmt.Errorf("failed to search articles: %w", err)
	}
	defer rows.Close()

	var articles []*entities.Article
	for rows.Next() {
		article := &entities.Article{}
		err := rows.Scan(
			&article.ID,
			&article.Tag,
			&article.Media,
			&article.PublishedAt,
			&article.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article: %w", err)
		}
		articles = append(articles, article)
	}

	return articles, nil
}

func (r *ArticleRepository) ListByCategory(ctx context.Context, lang, cat string) (*entities.CategoryArticle, error) {
	// Query to get categories with their articles filtered by language
	query := `
		SELECT 
			c.id AS category_id,
			c.name AS category_name,
			c.slug AS category_slug,
			a.id AS article_id,
			a.tag,
			a.media,
			al.locale,
			al.title,
			al.slug AS article_slug,
			al.description,
			al.content,
			al.published_at,
			al.updated_at
		FROM categories c
		INNER JOIN article_category ac ON c.id = ac.category_id
		INNER JOIN articles a ON ac.article_id = a.id
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE al.locale = $1 AND c.slug = $2
		ORDER BY al.published_at DESC
	`

	rows, err := r.db.Query(ctx, query, lang, cat)
	if err != nil {
		return nil, fmt.Errorf("failed to query articles by categories: %w", err)
	}
	defer rows.Close()

	var result *entities.CategoryArticle

	for rows.Next() {
		var (
			catID    uuid.UUID
			catName  string
			catSlug  string
			story    entities.Story
			rawMedia []byte // Use []byte to safely unmarshal JSONB media columns
		)

		err := rows.Scan(
			&catID,
			&catName,
			&catSlug,
			&story.ID,
			&story.Tag,
			&rawMedia,
			&story.Locale,
			&story.Title,
			&story.Slug,
			&story.Description,
			&story.Content,
			&story.PublishedAt,
			&story.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Unmarshal media JSON into map/struct if present
		if len(rawMedia) > 0 {
			var mediaMap map[string]any
			if err := json.Unmarshal(rawMedia, &mediaMap); err == nil {
				story.Media = mediaMap
			}
		}

		// Initialize CategoryArticle on first iteration
		if result == nil {
			result = &entities.CategoryArticle{
				ID:       catID.String(),
				Name:     catName,
				Slug:     catSlug,
				Articles: []*entities.Story{},
			}
		}

		result.Articles = append(result.Articles, &story)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}

	// Handle case where category exists but has no articles, or category doesn't exist
	if result == nil {
		return nil, fmt.Errorf("no category or articles found for slug: %s in lang: %s", cat, lang)
	}

	return result, nil
}
func (r *ArticleRepository) ListByCategories(ctx context.Context, lang string) ([]*entities.CategoryArticle, error) {
	// Query to get categories with their articles filtered by language
	query := `
		SELECT 
			c.id AS category_id,
			c.name AS category_name,
			c.slug AS category_slug,
			a.id AS article_id,
			a.tag,
			a.media,
			al.locale,
			al.title,
			al.slug AS article_slug,
			al.description,
			al.content,
			al.published_at,
			al.updated_at
		FROM categories c
		INNER JOIN article_category ac ON c.id = ac.category_id
		INNER JOIN articles a ON ac.article_id = a.id
		INNER JOIN article_locale al ON a.id = al.article_id
		WHERE al.locale = $1
		ORDER BY c.name ASC, al.published_at DESC
	`

	rows, err := r.db.Query(ctx, query, lang)
	if err != nil {
		return nil, fmt.Errorf("failed to query articles by categories: %w", err)
	}
	defer rows.Close()

	// Map to track and build unique CategoryArticle objects
	categoryMap := make(map[uuid.UUID]*entities.CategoryArticle)
	var categoryIDs []uuid.UUID

	for rows.Next() {
		var (
			catID    uuid.UUID
			catName  string
			catSlug  string
			story    entities.Story
			mediaMap map[string]any
		)

		err := rows.Scan(
			&catID,
			&catName,
			&catSlug,
			&story.ID,
			&story.Tag,
			&mediaMap,
			&story.Locale,
			&story.Title,
			&story.Slug,
			&story.Description,
			&story.Content,
			&story.PublishedAt,
			&story.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Convert JSON map to your Media entity if needed
		story.Media = mediaMap

		// Check if category already exists in map
		catArticle, exists := categoryMap[catID]
		if !exists {
			catArticle = &entities.CategoryArticle{
				ID:       catID.String(),
				Name:     catName,
				Slug:     catSlug,
				Articles: []*entities.Story{},
			}
			categoryMap[catID] = catArticle
			categoryIDs = append(categoryIDs, catID)
		}

		catArticle.Articles = append(catArticle.Articles, &story)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}

	// Preserve category order
	result := make([]*entities.CategoryArticle, 0, len(categoryIDs))
	for _, id := range categoryIDs {
		result = append(result, categoryMap[id])
	}

	return result, nil
}

func (r *ArticleRepository) AddCategory(ctx context.Context, articleID uuid.UUID, categoryID uuid.UUID) error {
	query := `
		INSERT INTO article_category (article_id, category_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`
	err := r.db.Exec(ctx, query, articleID, categoryID)
	if err != nil {
		return fmt.Errorf("failed to add category to article: %w", err)
	}
	return nil
}

func (r *ArticleRepository) RemoveCategory(ctx context.Context, articleID uuid.UUID, categoryID uuid.UUID) error {
	query := `DELETE FROM article_category WHERE article_id = $1 AND category_id = $2`
	err := r.db.Exec(ctx, query, articleID, categoryID)
	if err != nil {
		return fmt.Errorf("failed to remove category from article: %w", err)
	}
	return nil
}

func (r *ArticleRepository) CreateLocale(ctx context.Context, locale *entities.ArticleLocale) error {
	query := `
		INSERT INTO article_locale (article_id, editor_id, locale, title, slug, description, content, published_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`
	err := r.db.QueryRow(ctx, query,
		locale.ArticleID,
		locale.EditorID,
		locale.Locale,
		locale.Title,
		locale.Slug,
		locale.Description,
		locale.Content,
		locale.PublishedAt,
		locale.UpdatedAt,
	).Scan(&locale.ID)

	if err != nil {
		return fmt.Errorf("failed to create article locale: %w", err)
	}
	return nil
}

func (r *ArticleRepository) UpdateLocale(ctx context.Context, locale *entities.ArticleLocale) error {
	query := `
		UPDATE article_locale 
		SET title = $2, slug = $3, description = $4, content = $5, updated_at = $6
		WHERE id = $1
	`
	err := r.db.Exec(ctx, query,
		locale.ID,
		locale.Title,
		locale.Slug,
		locale.Description,
		locale.Content,
		locale.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to update article locale: %w", err)
	}
	return nil
}

func (r *ArticleRepository) DeleteLocale(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM article_locale WHERE id = $1`
	err := r.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete article locale: %w", err)
	}
	return nil
}

func (r *ArticleRepository) FindLocalesByArticleID(ctx context.Context, articleID uuid.UUID) ([]*entities.ArticleLocale, error) {
	query := `
		SELECT id, article_id, editor_id, locale, title, slug, description, content, published_at, updated_at
		FROM article_locale WHERE article_id = $1
	`
	rows, err := r.db.Query(ctx, query, articleID)
	if err != nil {
		return nil, fmt.Errorf("failed to find article locales: %w", err)
	}
	defer rows.Close()

	var locales []*entities.ArticleLocale
	for rows.Next() {
		locale := &entities.ArticleLocale{}
		err := rows.Scan(
			&locale.ID,
			&locale.ArticleID,
			&locale.EditorID,
			&locale.Locale,
			&locale.Title,
			&locale.Slug,
			&locale.Description,
			&locale.Content,
			&locale.PublishedAt,
			&locale.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan article locale: %w", err)
		}
		locales = append(locales, locale)
	}

	return locales, nil
}
