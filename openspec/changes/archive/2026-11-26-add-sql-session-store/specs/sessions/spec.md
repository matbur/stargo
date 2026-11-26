# Spec Delta

## ADDED Requirements

### Requirement: Durable SQL session store
The framework SHALL provide a session store backed by a SQL database that persists records across process restarts, encodes values as JSON, and stores timestamps as Unix nanoseconds.

#### Scenario: Save and reload
- **WHEN** a record is saved to the SQL store and loaded again before it expires
- **THEN** the loaded values and timestamps match the saved record

#### Scenario: Restart
- **WHEN** the process closes the database and a new process opens the same database
- **THEN** the session record still loads

#### Scenario: Expired record
- **WHEN** a record is loaded after its expiry
- **THEN** the load reports no record and removes the stored row

#### Scenario: Delete
- **WHEN** a record is deleted
- **THEN** a later load reports no record

#### Scenario: Bulk expiry
- **WHEN** the store sweeps expired records
- **THEN** expired rows are removed, live rows remain, and the count reports how many were removed

#### Scenario: Schema creation
- **WHEN** an application asks the store to create its schema
- **THEN** the configured table exists and accepts session rows

#### Scenario: Configurable table
- **WHEN** the store is created with another table name
- **THEN** every read, write, delete, and sweep uses that table

#### Scenario: Dialect placeholders
- **WHEN** the store targets a dialect that uses numbered placeholders
- **THEN** queries bind arguments in that dialect, and a `?` dialect keeps question marks

#### Scenario: Invalid table name
- **WHEN** the store is created with a table name that is not a plain SQL identifier
- **THEN** creation fails instead of building an unsafe query
