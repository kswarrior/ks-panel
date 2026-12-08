package dbprov

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// mongoEngine provisions a MongoDB database + a readWrite user scoped to that
// database. MongoDB has no server-wide "create database" DDL: a database
// materialises on the first write, so provisioning creates a small marker
// collection and an explicit user with a readWrite role on that database.
type mongoEngine struct{}

func (*mongoEngine) Name() string        { return "mongodb" }
func (*mongoEngine) Aliases() []string   { return []string{"mongo"} }
func (*mongoEngine) DefaultPort() int    { return 27017 }
func (*mongoEngine) MaxDatabaseNameLen() int { return 63 }
func (*mongoEngine) MaxUsernameLen() int     { return 63 }
func (*mongoEngine) BackupMode() string      { return "" }

func (*mongoEngine) ValidateDatabaseName(name string) error {
	if !mongoDBNameRe.MatchString(name) {
		return fmt.Errorf("%w: MongoDB database names must be 1-63 letters, digits, dots, underscores or hyphens", ErrInvalidName)
	}
	return nil
}

func (*mongoEngine) ValidateUsername(name string) error {
	if !mongoUsernameRe.MatchString(name) {
		return fmt.Errorf("%w: MongoDB usernames must be 1-63 letters, digits, dots, underscores or hyphens", ErrInvalidUsername)
	}
	return nil
}

func (*mongoEngine) ValidatePassword(password string) error { return ValidatePassword(password) }

func (*mongoEngine) GeneratePassword() (string, error) { return GeneratePassword() }

func (e *mongoEngine) uri(host Host, user, password, authSource string) string {
	u := url.URL{
		Scheme: "mongodb",
		Host:   net.JoinHostPort(host.Address, strconv.Itoa(host.Port)),
		Path:   "/",
	}
	if user != "" {
		u.User = url.UserPassword(user, password)
	}
	q := u.Query()
	q.Set("authSource", authSource)
	q.Set("connectTimeoutMS", "8000")
	q.Set("serverSelectionTimeoutMS", "8000")
	if host.TLS {
		q.Set("tls", "true")
		if hostOption(host, "tls_mode", "") == "skip-verify" {
			q.Set("tlsInsecure", "true")
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (e *mongoEngine) connect(ctx context.Context, host Host, user, password, authSource string) (*mongo.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(e.uri(host, user, password, authSource)))
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("connect: %w", err)
	}
	return client, nil
}

func (e *mongoEngine) adminSource(host Host) string {
	if v := hostOption(host, "auth_source", ""); v != "" {
		return v
	}
	return hostOption(host, "authsource", "admin")
}

func (e *mongoEngine) Test(ctx context.Context, host Host) (string, error) {
	client, err := e.connect(ctx, host, host.AdminUsername, host.AdminPassword, e.adminSource(host))
	if err != nil {
		return "", err
	}
	defer client.Disconnect(context.Background())
	var out bson.M
	if err := client.Database("admin").RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&out); err != nil {
		return "", fmt.Errorf("read version: %w", err)
	}
	version, _ := out["version"].(string)
	if version == "" {
		version = "unknown"
	}
	return "MongoDB " + version, nil
}

func mongoCode(err error) int {
	var ce mongo.CommandError
	if errors.As(err, &ce) {
		return int(ce.Code)
	}
	return 0
}

func mongoUserExists(err error) bool {
	if err == nil {
		return false
	}
	return mongoCode(err) == 51003 || strings.Contains(strings.ToLower(err.Error()), "already exists")
}

func mongoNamespaceExists(err error) bool {
	return err != nil && (mongoCode(err) == 48 || strings.Contains(strings.ToLower(err.Error()), "namespace exists"))
}

func mongoUserMissing(err error) bool {
	return err != nil && (mongoCode(err) == 11 || strings.Contains(strings.ToLower(err.Error()), "user not found"))
}

func (e *mongoEngine) Provision(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	if err := e.ValidatePassword(res.Password); err != nil {
		return err
	}
	client, err := e.connect(ctx, host, host.AdminUsername, host.AdminPassword, e.adminSource(host))
	if err != nil {
		return err
	}
	defer client.Disconnect(context.Background())

	db := client.Database(res.Name)
	if err := db.CreateCollection(ctx, "_kspanel_meta"); err != nil && !mongoNamespaceExists(err) {
		return fmt.Errorf("create database: %w", err)
	}
	roles := bson.A{bson.D{{Key: "role", Value: "readWrite"}, {Key: "db", Value: res.Name}}}
	create := bson.D{
		{Key: "createUser", Value: res.Username},
		{Key: "pwd", Value: res.Password},
		{Key: "roles", Value: roles},
	}
	if err := db.RunCommand(ctx, create).Err(); err != nil {
		if !mongoUserExists(err) {
			return fmt.Errorf("create user: %w", err)
		}
		update := bson.D{
			{Key: "updateUser", Value: res.Username},
			{Key: "pwd", Value: res.Password},
			{Key: "roles", Value: roles},
		}
		if err := db.RunCommand(ctx, update).Err(); err != nil {
			return fmt.Errorf("update user: %w", err)
		}
	}
	return nil
}

func (e *mongoEngine) RotatePassword(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	if err := e.ValidatePassword(res.Password); err != nil {
		return err
	}
	client, err := e.connect(ctx, host, host.AdminUsername, host.AdminPassword, e.adminSource(host))
	if err != nil {
		return err
	}
	defer client.Disconnect(context.Background())
	cmd := bson.D{
		{Key: "updateUser", Value: res.Username},
		{Key: "pwd", Value: res.Password},
	}
	if err := client.Database(res.Name).RunCommand(ctx, cmd).Err(); err != nil {
		return fmt.Errorf("rotate password: %w", err)
	}
	return nil
}

func (e *mongoEngine) Drop(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateDatabaseName(res.Name); err != nil {
		return err
	}
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	client, err := e.connect(ctx, host, host.AdminUsername, host.AdminPassword, e.adminSource(host))
	if err != nil {
		return err
	}
	defer client.Disconnect(context.Background())
	db := client.Database(res.Name)
	if err := db.RunCommand(ctx, bson.D{{Key: "dropUser", Value: res.Username}}).Err(); err != nil && !mongoUserMissing(err) {
		return fmt.Errorf("drop user: %w", err)
	}
	if err := db.Drop(ctx); err != nil {
		return fmt.Errorf("drop database: %w", err)
	}
	return nil
}

func (e *mongoEngine) TestCredentials(ctx context.Context, host Host, res Resource) error {
	if err := e.ValidateUsername(res.Username); err != nil {
		return err
	}
	client, err := e.connect(ctx, host, res.Username, res.Password, res.Name)
	if err != nil {
		return err
	}
	defer client.Disconnect(context.Background())
	coll := client.Database(res.Name).Collection("_kspanel_probe")
	probeID := fmt.Sprintf("probe_%d", time.Now().UnixNano())
	if _, err := coll.InsertOne(ctx, bson.M{"_id": probeID}); err != nil {
		return fmt.Errorf("write probe failed: %w", err)
	}
	_, _ = coll.DeleteOne(ctx, bson.M{"_id": probeID})
	return nil
}

func (*mongoEngine) ConnectionURI(host Host, res Resource) string {
	addr, port := publicAddress(host)
	u := url.URL{
		Scheme: "mongodb",
		Host:   net.JoinHostPort(addr, strconv.Itoa(port)),
		Path:   "/" + res.Name,
		User:   url.UserPassword(res.Username, res.Password),
	}
	q := u.Query()
	q.Set("authSource", res.Name)
	u.RawQuery = q.Encode()
	return u.String()
}
