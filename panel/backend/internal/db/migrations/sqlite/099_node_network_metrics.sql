-- 099_node_network_metrics.sql: Add network I/O metrics to nodes table
ALTER TABLE nodes ADD COLUMN net_rx_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nodes ADD COLUMN net_tx_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nodes ADD COLUMN hw_network_ok INTEGER NOT NULL DEFAULT 0;