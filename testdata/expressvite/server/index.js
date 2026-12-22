const express = require('express')
const app = express()
app.get('/api/hello', (req, res) => res.json({ hello: 'from express' }))
app.listen(Number(process.env.PORT), '127.0.0.1', () => console.log('server listening on ' + process.env.PORT))
