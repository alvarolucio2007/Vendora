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
    name = $1,
    cpf = $2,
    email = $3,
    password_hash = $4,
    updated_at = $5
WHERE id = $6;

-- name: DeleteUser :exec
DELETE FROM users
WHERE id = $1;
