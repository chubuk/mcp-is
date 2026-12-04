package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AIKey struct {
	ID                string
	UserID            string
	ShopID            string
	ShopName          string
	ConnectionName    string
	KeyHash           string
	Name              string
	AvailableCommands string
	CommandPolicy     string // JSON политики (default/groups/commands)
	PDNEnabled        bool
	LastUsedAt        string
	CreatedAt         string
}

type AIKeyRepository struct {
	db *pgxpool.Pool
}

func NewAIKeyRepository(db *pgxpool.Pool) *AIKeyRepository {
	return &AIKeyRepository{db: db}
}

func (r *AIKeyRepository) Create(userID, keyHash, name string) (*AIKey, error) {
	return r.CreateForShop(userID, "", keyHash, name)
}

// CreateForShop creates a key; empty shopID means the user's default shop (personal mode).
func (r *AIKeyRepository) CreateForShop(userID, shopID, keyHash, name string) (*AIKey, error) {
	var k AIKey
	err := r.db.QueryRow(context.Background(),
		`INSERT INTO ai_keys (user_id, shop_id, key_hash, name)
		 VALUES ($1, NULLIF($2,'')::uuid, $3, $4)
		 RETURNING id, user_id, key_hash, COALESCE(name,''), created_at::text`,
		userID, shopID, keyHash, nullStr(name),
	).Scan(&k.ID, &k.UserID, &k.KeyHash, &k.Name, &k.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("create ai key: %w", err)
	}
	k.ShopID = shopID
	return &k, nil
}

// CountByShop — число ИИ-ключей, привязанных к магазину (лимит тарифа plans.max_ai_keys).
func (r *AIKeyRepository) CountByShop(ctx context.Context, shopID string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM ai_keys WHERE shop_id = $1`, shopID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count ai keys by shop: %w", err)
	}
	return n, nil
}

func (r *AIKeyRepository) GetByHash(keyHash string) (*AIKey, error) {
	var k AIKey
	err := r.db.QueryRow(context.Background(),
		`SELECT k.id, k.user_id, COALESCE(k.shop_id::text,''), k.key_hash, COALESCE(k.name,''), COALESCE(k.connection_name,''), COALESCE(s.name,''), COALESCE(k.command_policy,''), COALESCE(k.last_used_at::text,''), k.created_at::text
		 FROM ai_keys k LEFT JOIN shops s ON s.id = k.shop_id
		 WHERE k.key_hash = $1`, keyHash,
	).Scan(&k.ID, &k.UserID, &k.ShopID, &k.KeyHash, &k.Name, &k.ConnectionName, &k.ShopName, &k.CommandPolicy, &k.LastUsedAt, &k.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("ai key not found: %w", err)
	}
	return &k, nil
}

func (r *AIKeyRepository) ListByUserID(userID string) ([]AIKey, error) {
	rows, err := r.db.Query(context.Background(),
		`SELECT k.id, k.user_id, COALESCE(k.shop_id::text,''), k.key_hash, COALESCE(k.name,''), COALESCE(k.connection_name,''), COALESCE(s.name,''), COALESCE(k.command_policy,''), COALESCE(k.last_used_at::text,''), k.created_at::text
		 FROM ai_keys k LEFT JOIN shops s ON s.id = k.shop_id
		 WHERE k.user_id = $1 ORDER BY k.created_at DESC`, userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list ai keys: %w", err)
	}
	defer rows.Close()

	var keys []AIKey
	for rows.Next() {
		var k AIKey
		if err := rows.Scan(&k.ID, &k.UserID, &k.ShopID, &k.KeyHash, &k.Name, &k.ConnectionName, &k.ShopName, &k.CommandPolicy, &k.LastUsedAt, &k.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan ai key: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, nil
}

func (r *AIKeyRepository) ListByUserIDFiltered(userID string, page, perPage int) ([]AIKey, int, error) {
	offset := (page - 1) * perPage
	if offset < 0 {
		offset = 0
	}

	var total int
	err := r.db.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM ai_keys WHERE user_id = $1`, userID,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count ai keys: %w", err)
	}

	rows, err := r.db.Query(context.Background(),
		`SELECT k.id, k.user_id, COALESCE(k.shop_id::text,''), k.key_hash, COALESCE(k.name,''), COALESCE(k.connection_name,''), COALESCE(s.name,''), k.pdn_enabled, COALESCE(k.command_policy,''), COALESCE(k.last_used_at::text,''), k.created_at::text
		 FROM ai_keys k LEFT JOIN shops s ON s.id = k.shop_id
		 WHERE k.user_id = $1 ORDER BY k.created_at DESC LIMIT $2 OFFSET $3`,
		userID, perPage, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list ai keys filtered: %w", err)
	}
	defer rows.Close()

	var keys []AIKey
	for rows.Next() {
		var k AIKey
		if err := rows.Scan(&k.ID, &k.UserID, &k.ShopID, &k.KeyHash, &k.Name, &k.ConnectionName, &k.ShopName, &k.PDNEnabled, &k.CommandPolicy, &k.LastUsedAt, &k.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan ai key: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, total, nil
}

func (r *AIKeyRepository) UpdateLastUsed(id string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET last_used_at = NOW() WHERE id = $1`, id,
	)
	return err
}

func (r *AIKeyRepository) Delete(id string) error {
	_, err := r.db.Exec(context.Background(), `DELETE FROM ai_keys WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete ai key: %w", err)
	}
	return nil
}

// UpdateCommandPolicy сохраняет JSON-политику ИИ-ключа (default/groups/commands).
func (r *AIKeyRepository) UpdateCommandPolicy(id, policyJSON string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET command_policy = $1 WHERE id = $2`, policyJSON, id,
	)
	return err
}

func (r *AIKeyRepository) UpdatePDNEnabled(id string, enabled bool) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET pdn_enabled = $1 WHERE id = $2`, enabled, id,
	)
	return err
}

func (r *AIKeyRepository) UpdateName(id, name string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET name = $1 WHERE id = $2`, name, id,
	)
	return err
}

// UpdateKeyHash replaces the secret hash (key rotation); the old secret stops authenticating.
func (r *AIKeyRepository) UpdateKeyHash(id, keyHash string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET key_hash = $1 WHERE id = $2`, keyHash, id,
	)
	if err != nil {
		return fmt.Errorf("update ai key hash: %w", err)
	}
	return nil
}

// UpdateConnectionName sets the connection alias; empty string stores NULL (legacy state).
func (r *AIKeyRepository) UpdateConnectionName(id, connectionName string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET connection_name = NULLIF($1,'') WHERE id = $2`, connectionName, id,
	)
	if err != nil {
		return fmt.Errorf("update ai key connection name: %w", err)
	}
	return nil
}

// UpdateShopBinding sets shop_id and connection_name together; empty values store NULL.
func (r *AIKeyRepository) UpdateShopBinding(id, shopID, connectionName string) error {
	_, err := r.db.Exec(context.Background(),
		`UPDATE ai_keys SET shop_id = NULLIF($1,'')::uuid, connection_name = NULLIF($2,'') WHERE id = $3`,
		shopID, connectionName, id,
	)
	if err != nil {
		return fmt.Errorf("update ai key shop binding: %w", err)
	}
	return nil
}

func (r *AIKeyRepository) GetByID(id string) (*AIKey, error) {
	var k AIKey
	err := r.db.QueryRow(context.Background(),
		`SELECT k.id, k.user_id, COALESCE(k.shop_id::text,''), k.key_hash, COALESCE(k.name,''), COALESCE(k.connection_name,''), COALESCE(s.name,''), COALESCE(k.available_commands,''), COALESCE(k.command_policy,''), k.pdn_enabled, COALESCE(k.last_used_at::text,''), k.created_at::text
		 FROM ai_keys k LEFT JOIN shops s ON s.id = k.shop_id
		 WHERE k.id = $1`, id,
	).Scan(&k.ID, &k.UserID, &k.ShopID, &k.KeyHash, &k.Name, &k.ConnectionName, &k.ShopName, &k.AvailableCommands, &k.CommandPolicy, &k.PDNEnabled, &k.LastUsedAt, &k.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("ai key not found: %w", err)
	}
	return &k, nil
}
