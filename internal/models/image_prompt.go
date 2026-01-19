package models

import "database/sql"

type ImagePrompt struct {
	ID        int64
	ArticleID int64
	Prompt    string
	Order     int
	ImagePath string
}

func CreateImagePrompt(db *sql.DB, ip *ImagePrompt) error {
	res, err := db.Exec(`
		INSERT INTO image_prompts (article_id, prompt, "order")
		VALUES (?, ?, ?)
	`, ip.ArticleID, ip.Prompt, ip.Order)
	if err != nil {
		return err
	}
	ip.ID, err = res.LastInsertId()
	return err
}

func GetImagePrompt(db *sql.DB, id int64) (*ImagePrompt, error) {
	ip := &ImagePrompt{}
	err := db.QueryRow(`
		SELECT id, article_id, prompt, "order", COALESCE(image_path, '')
		FROM image_prompts WHERE id = ?
	`, id).Scan(&ip.ID, &ip.ArticleID, &ip.Prompt, &ip.Order, &ip.ImagePath)
	if err != nil {
		return nil, err
	}
	return ip, nil
}

func GetImagePromptsByArticle(db *sql.DB, articleID int64) ([]*ImagePrompt, error) {
	rows, err := db.Query(`
		SELECT id, article_id, prompt, "order", COALESCE(image_path, '')
		FROM image_prompts WHERE article_id = ? ORDER BY "order"
	`, articleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var prompts []*ImagePrompt
	for rows.Next() {
		ip := &ImagePrompt{}
		if err := rows.Scan(&ip.ID, &ip.ArticleID, &ip.Prompt, &ip.Order, &ip.ImagePath); err != nil {
			return nil, err
		}
		prompts = append(prompts, ip)
	}
	return prompts, rows.Err()
}

func UpdateImagePrompt(db *sql.DB, ip *ImagePrompt) error {
	_, err := db.Exec(`
		UPDATE image_prompts SET prompt = ?, "order" = ?
		WHERE id = ?
	`, ip.Prompt, ip.Order, ip.ID)
	return err
}

func DeleteImagePrompt(db *sql.DB, id int64) error {
	_, err := db.Exec(`DELETE FROM image_prompts WHERE id = ?`, id)
	return err
}

func DeleteImagePromptsByArticle(db *sql.DB, articleID int64) error {
	_, err := db.Exec(`DELETE FROM image_prompts WHERE article_id = ?`, articleID)
	return err
}

func UpdateImagePromptPath(db *sql.DB, id int64, imagePath string) error {
	_, err := db.Exec(`UPDATE image_prompts SET image_path = ? WHERE id = ?`, imagePath, id)
	return err
}

func GetImagePromptByArticleAndOrder(db *sql.DB, articleID int64, order int) (*ImagePrompt, error) {
	ip := &ImagePrompt{}
	err := db.QueryRow(`
		SELECT id, article_id, prompt, "order", COALESCE(image_path, '')
		FROM image_prompts WHERE article_id = ? AND "order" = ?
	`, articleID, order).Scan(&ip.ID, &ip.ArticleID, &ip.Prompt, &ip.Order, &ip.ImagePath)
	if err != nil {
		return nil, err
	}
	return ip, nil
}
