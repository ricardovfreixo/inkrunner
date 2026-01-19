package models

import (
	"database/sql"
	"time"
)

type Platform string

const (
	PlatformTwitter  Platform = "twitter"
	PlatformLinkedIn Platform = "linkedin"
	PlatformMedium   Platform = "medium"
	PlatformWebsite  Platform = "website"
)

type PlatformVersion struct {
	ID          int64
	ArticleID   int64
	Platform    Platform
	Content     string
	CopiedAt    *time.Time
	PublishedAt *time.Time
	ExternalURL string
}

func CreatePlatformVersion(db *sql.DB, pv *PlatformVersion) error {
	res, err := db.Exec(`
		INSERT INTO platform_versions (article_id, platform, content, copied_at, published_at, external_url)
		VALUES (?, ?, ?, ?, ?, ?)
	`, pv.ArticleID, pv.Platform, pv.Content, pv.CopiedAt, pv.PublishedAt, pv.ExternalURL)
	if err != nil {
		return err
	}
	pv.ID, err = res.LastInsertId()
	return err
}

func GetPlatformVersion(db *sql.DB, id int64) (*PlatformVersion, error) {
	pv := &PlatformVersion{}
	err := db.QueryRow(`
		SELECT id, article_id, platform, content, copied_at, published_at, external_url
		FROM platform_versions WHERE id = ?
	`, id).Scan(&pv.ID, &pv.ArticleID, &pv.Platform, &pv.Content, &pv.CopiedAt, &pv.PublishedAt, &pv.ExternalURL)
	if err != nil {
		return nil, err
	}
	return pv, nil
}

func GetPlatformVersionsByArticle(db *sql.DB, articleID int64) ([]*PlatformVersion, error) {
	rows, err := db.Query(`
		SELECT id, article_id, platform, content, copied_at, published_at, external_url
		FROM platform_versions WHERE article_id = ?
	`, articleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []*PlatformVersion
	for rows.Next() {
		pv := &PlatformVersion{}
		if err := rows.Scan(&pv.ID, &pv.ArticleID, &pv.Platform, &pv.Content, &pv.CopiedAt, &pv.PublishedAt, &pv.ExternalURL); err != nil {
			return nil, err
		}
		versions = append(versions, pv)
	}
	return versions, rows.Err()
}

func GetPlatformVersionByArticleAndPlatform(db *sql.DB, articleID int64, platform Platform) (*PlatformVersion, error) {
	pv := &PlatformVersion{}
	err := db.QueryRow(`
		SELECT id, article_id, platform, content, copied_at, published_at, external_url
		FROM platform_versions WHERE article_id = ? AND platform = ?
	`, articleID, platform).Scan(&pv.ID, &pv.ArticleID, &pv.Platform, &pv.Content, &pv.CopiedAt, &pv.PublishedAt, &pv.ExternalURL)
	if err != nil {
		return nil, err
	}
	return pv, nil
}

func UpdatePlatformVersion(db *sql.DB, pv *PlatformVersion) error {
	_, err := db.Exec(`
		UPDATE platform_versions SET content = ?, copied_at = ?, published_at = ?, external_url = ?
		WHERE id = ?
	`, pv.Content, pv.CopiedAt, pv.PublishedAt, pv.ExternalURL, pv.ID)
	return err
}

func DeletePlatformVersion(db *sql.DB, id int64) error {
	_, err := db.Exec(`DELETE FROM platform_versions WHERE id = ?`, id)
	return err
}

func MarkCopied(db *sql.DB, id int64) error {
	now := time.Now()
	_, err := db.Exec(`UPDATE platform_versions SET copied_at = ? WHERE id = ?`, now, id)
	return err
}

func MarkPublished(db *sql.DB, id int64, externalURL string) error {
	now := time.Now()
	_, err := db.Exec(`UPDATE platform_versions SET published_at = ?, external_url = ? WHERE id = ?`, now, externalURL, id)
	return err
}
