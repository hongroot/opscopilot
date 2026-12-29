from http.server import BaseHTTPRequestHandler,HTTPServer
class Redirect(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(302)
        self.send_header('Location','http://127.0.0.1:3000/')
        self.end_headers()
HTTPServer(('127.0.0.1',8765),Redirect).serve_forever()
