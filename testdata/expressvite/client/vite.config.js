export default {
  server: {
    host: '127.0.0.1',
    port: Number(process.env.VITE_PORT),
    strictPort: true,
    proxy: { '/api': 'http://127.0.0.1:' + process.env.API_PORT },
  },
}
