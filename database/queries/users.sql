-- name: CreateUser :exec
INSERT INTO users (
    id,name,cpf,email,password_hash,created_at
) VALUES (
    $1,$2,$3,$4,$5,$6
);

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 LIMIT 1;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE LOWER(email) = LOWER($1) LIMIT 1;

-- name: UpdateUser :exec
UPDATE users
SET
    name = COALESCE(NULLIF($1,''),name),
    cpf = COALESCE(NULLIF($2,''),cpf),
    email = COALESCE(NULLIF($3,''),email),
    password_hash = COALESCE($4,password_hash),
    updated_at = $5
WHERE id = $6;

-- name: DeleteUser :exec
DELETE FROM users
WHERE id = $1;
