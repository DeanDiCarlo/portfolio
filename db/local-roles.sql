\getenv reader_password READER_PASSWORD
\getenv writer_password WRITER_PASSWORD

SELECT format('CREATE ROLE observatory_reader LOGIN PASSWORD %L', :'reader_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'observatory_reader') \gexec
SELECT format('CREATE ROLE observatory_writer LOGIN PASSWORD %L', :'writer_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'observatory_writer') \gexec

GRANT USAGE ON SCHEMA observatory TO observatory_reader, observatory_writer;
GRANT SELECT ON observatory.project_history TO observatory_reader, observatory_writer;
GRANT INSERT ON observatory.project_history TO observatory_writer;
