package database

import "sync"

// mu protects the connections: the health monitor replaces them while the requests read them
var mu sync.RWMutex

// Databases holds all the database connections
type Databases struct {
	postgres PostgresDB
	redis    RedisDB
}

// Postgres returns the postgres database connection
func (db *Databases) Postgres() PostgresDB {
	mu.RLock()
	defer mu.RUnlock()
	return db.postgres
}

// Redis returns the redis database connection
func (db *Databases) Redis() RedisDB {
	mu.RLock()
	defer mu.RUnlock()
	return db.redis
}

// SetPostgres sets the postgres database connection while preserving other connections
func (db *Databases) SetPostgres(postgres PostgresDB) {
	mu.Lock()
	previous := db.postgres
	db.postgres = postgres
	mu.Unlock()
	previous.Close()
}

// SetRedis sets the redis database connection while preserving other connections
func (db *Databases) SetRedis(redis RedisDB) {
	mu.Lock()
	previous := db.redis
	db.redis = redis
	mu.Unlock()
	previous.Close()
}

// CloseAll closes all database connections
func (db *Databases) CloseAll() {
	db.Postgres().Close()
	db.Redis().Close()
}

var _databases Databases

// DB returns the global Databases struct
func DB() *Databases {
	return &_databases
}

// ReplaceGlobals replaces the global Databases struct with the provided one
func ReplaceGlobals(databases Databases) func() {
	mu.Lock()
	defer mu.Unlock()
	prev := _databases
	_databases = databases
	return func() {
		mu.Lock()
		defer mu.Unlock()
		_databases = prev
	}
}
