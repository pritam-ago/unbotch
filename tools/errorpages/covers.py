# The home page's table of languages and services, in rows by kind. To add one, add a line to its
# kind: its name and its mark, the id of a <symbol> in site/icons.svg ("any" is a plain square,
# when it has none). The rows wrap, so they can keep growing.
# A name that starts with "+" is shown but not counted: it isn't a service of its own.
# Rebuild with python3 tools/errorpages/build.py .
READS = [
    ("Scripting", [
        ("JavaScript", "js"),
        ("TypeScript", "ts"),
        ("Python", "python"),
        ("Ruby", "ruby"),
        ("PHP", "php"),
        ("Perl", "perl"),
        ("Lua", "lua"),
    ]),
    ("Compiled", [
        ("Go", "go"),
        ("Rust", "rust"),
        ("C, C++", "cpp"),
        ("Zig", "zig"),
        ("Swift", "swift"),
        ("Dart, Flutter", "flutter"),
        ("Haskell", "haskell"),
    ]),
    ("JVM and others", [
        ("Java", "java"),
        ("Kotlin", "kotlin"),
        ("Scala", "scala"),
        ("Clojure", "clojure"),
        ("C#", "dotnet"),
        ("Elixir", "elixir"),
        ("R", "r"),
    ]),
]
STARTS = [
    ("Databases", [
        ("PostgreSQL", "postgres"),
        ("MySQL", "mysql"),
        ("SQL Server", "database"),
        ("MongoDB", "mongodb"),
        ("Cassandra", "cassandra"),
        ("DynamoDB", "database"),
        ("CouchDB", "database"),
        ("Neo4j", "neo4j"),
        ("ArangoDB", "arangodb"),
        ("SurrealDB", "surrealdb"),
        ("ClickHouse", "clickhouse"),
        ("InfluxDB", "influxdb"),
    ]),
    ("Caches, queues", [
        ("Redis", "redis"),
        ("Memcached", "memory"),
        ("RabbitMQ", "rabbitmq"),
        ("Kafka", "kafka"),
        ("NATS", "nats"),
        ("MQTT", "mqtt"),
    ]),
    ("Search, vectors", [
        ("Elasticsearch", "elastic"),
        ("OpenSearch", "opensearch"),
        ("Meilisearch", "meili"),
        ("Typesense", "lookup"),
        ("Qdrant", "qdrant"),
        ("Weaviate", "points"),
        ("Chroma", "points"),
    ]),
    ("Cloud, tools", [
        ("S3 storage", "bucket"),
        ("LocalStack", "cloud"),
        ("Vault", "vault"),
        ("Consul", "consul"),
        ("etcd", "etcd"),
        ("ZooKeeper", "any"),
        ("Temporal", "temporal"),
        ("Mailpit", "mail"),
        ("Gotenberg", "page"),
        ("+ your compose file", "docker"),
    ]),
]
