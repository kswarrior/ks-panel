#!/bin/bash
set -e

echo "=== Starting Pterodactyl Panel v2 (Beta) ==="

# Create data directories
mkdir -p data/var data/nginx data/certs data/logs data/extensions data/public/assets/extensions data/mysql data/redis

# Start database and cache first
echo "Starting database and Redis..."
docker compose up -d database cache

# Wait for database to be ready
echo "Waiting for database to be ready..."
sleep 10

# Run migrations
echo "Running database migrations..."
docker compose run --rm panel php artisan migrate --seed --force --no-interaction

# Create demo user
echo "Creating demo user..."
docker compose run --rm panel php artisan p:user:make --email=demo@example.com --username=demo --name="Demo User" --password=demo123 --admin=1 --no-interaction || true

# Start panel
echo "Starting panel..."
docker compose up -d panel

# Wait for panel to be ready
echo "Waiting for panel to start..."
sleep 15

# Check if panel is running
if curl -s http://localhost:8080 > /dev/null; then
    echo "=== Panel is running at http://localhost:8080 ==="
else
    echo "Panel might still be starting. Check logs with: docker compose logs panel"
fi

echo ""
echo "=== Next: Set up Cloudflare Tunnel ==="
echo "Run the following command in a separate terminal to create a tunnel:"
echo ""
echo "cloudflared tunnel --url http://localhost:8080"
echo ""
echo "This will give you a public URL like: https://random-name.trycloudflare.com"
echo ""
echo "Demo credentials:"
echo "  Email: demo@example.com"
echo "  Username: demo"
echo "  Password: demo123"
echo ""
echo "To stop: docker compose down"
echo "To view logs: docker compose logs -f"