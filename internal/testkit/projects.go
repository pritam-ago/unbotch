package testkit

import (
	"net"
	"strconv"
	"testing"
)

// A made-up project laid out like a real one: a Next.js client, a tsx server, MongoDB on a port
// that isn't the usual one, MinIO, and a compose file one folder up from the server.
func Gumbo(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"docker-compose.yml": "services:\n" +
			"  minio:\n    image: minio/minio:latest\n    ports:\n      - \"9000:9000\" # S3 API\n      - \"9001:9001\"\n" +
			"  createbucket:\n    image: minio/mc:latest\n    depends_on:\n      - minio\n" +
			"  mongo:\n    image: mongo:7\n    ports:\n      # MONGO_PORT=27018 docker compose up -d\n      - \"${MONGO_PORT:-27017}:27017\"\n" +
			"volumes:\n  mongo-data:\n",
		"server/package.json": `{"name":"server","scripts":{"dev":"tsx watch server.ts"},"dependencies":{"mongoose":"7","@aws-sdk/client-s3":"3","express":"4"}}`,
		"server/.env": "PORT=3000\nMONGODB_URI=mongodb://admin:hunter2@127.0.0.1:27018/gumbo?authSource=admin\n" +
			"S3_ENDPOINT=http://127.0.0.1:9000\nJWT_SECRET=s3cr3t-value\n",
		"server/server.ts":    "import 'dotenv/config'\nmongoose.connect(process.env.MONGODB_URI!)\napp.listen(process.env.PORT || 3000)\n",
		"client/package.json": `{"name":"client","scripts":{"dev":"next dev -p 5000"},"dependencies":{"next":"14"}}`,
		"client/.env":         "NEXT_PUBLIC_API_BASE_URL=http://localhost:3000\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	return Setup(t, files)
}

// ListenOn holds a port on 127.0.0.1 for the test, as another program would.
func ListenOn(t *testing.T, port int) interface{ Close() error } {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

const ComposeNamesFile = "services:\n" +
	"  mongo:\n    image: mongo:7\n    ports:\n      - \"27018:27017\"\n" +
	"  redis:\n    image: redis:7\n"

const MongooseUndefined = "MongooseError: The `uri` parameter to `openUri()` must be a string, got \"undefined\". Make sure the first parameter to `mongoose.connect()` or `mongoose.createConnection()` is a string."
