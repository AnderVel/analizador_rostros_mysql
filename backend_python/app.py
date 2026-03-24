from flask import Flask, request, jsonify, send_from_directory, render_template
from deepface import DeepFace
import pymysql
import os

app = Flask(__name__)

UPLOAD_FOLDER = "uploads"
os.makedirs(UPLOAD_FOLDER, exist_ok=True)

DB_CONFIG = {
    "host": "127.0.0.1",
    "user": "root",
    "password": "123456",
    "database": "rostrosdb",
    "port": 3306
}

def get_connection():
    return pymysql.connect(
        host=DB_CONFIG["host"],
        user=DB_CONFIG["user"],
        password=DB_CONFIG["password"],
        database=DB_CONFIG["database"],
        port=DB_CONFIG["port"],
        cursorclass=pymysql.cursors.DictCursor
    )

def init_db():
    conn = get_connection()
    with conn.cursor() as cur:
        cur.execute("""
            CREATE TABLE IF NOT EXISTS faces (
                id INT AUTO_INCREMENT PRIMARY KEY,
                file_name VARCHAR(255) NOT NULL,
                file_path VARCHAR(255) NOT NULL,
                age INT,
                gender VARCHAR(50),
                emotion VARCHAR(50),
                created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
            )
        """)

        cur.execute("""
            CREATE TABLE IF NOT EXISTS query_history (
                id INT AUTO_INCREMENT PRIMARY KEY,
                query_text TEXT NOT NULL,
                result_status VARCHAR(20) NOT NULL,
                error_message TEXT,
                created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
            )
        """)
    conn.commit()
    conn.close()

@app.route("/uploads/<path:filename>")
def uploaded_file(filename):
    return send_from_directory(UPLOAD_FOLDER, filename)

@app.route("/", methods=["GET"])
def home():
    conn = get_connection()
    with conn.cursor() as cur:
        cur.execute("""
            SELECT id, file_name, file_path, age, gender, emotion, created_at
            FROM faces
            ORDER BY id DESC
        """)
        faces = cur.fetchall()
    conn.close()

    return render_template("index.html", faces=faces, message=None, error=None)

@app.route("/analyze", methods=["POST"])
def analyze_image():
    if "image" not in request.files:
        return render_template("index.html", faces=[], message=None, error="No se envió ninguna imagen")

    file = request.files["image"]

    if file.filename == "":
        return render_template("index.html", faces=[], message=None, error="No seleccionaste ninguna imagen")

    save_path = os.path.join(UPLOAD_FOLDER, file.filename)
    file.save(save_path)

    try:
        result = DeepFace.analyze(
            img_path=save_path,
            actions=["age", "gender", "emotion"],
            enforce_detection=False
        )

        if isinstance(result, list):
            result = result[0]

        age = int(result.get("age", 0))
        gender = str(result.get("dominant_gender", "")).lower()
        emotion = str(result.get("dominant_emotion", "")).lower()

        conn = get_connection()
        with conn.cursor() as cur:
            cur.execute("""
                INSERT INTO faces (file_name, file_path, age, gender, emotion)
                VALUES (%s, %s, %s, %s, %s)
            """, (file.filename, save_path, age, gender, emotion))
        conn.commit()

        with conn.cursor() as cur:
            cur.execute("""
                SELECT id, file_name, file_path, age, gender, emotion, created_at
                FROM faces
                ORDER BY id DESC
            """)
            faces = cur.fetchall()

        conn.close()

        return render_template(
            "index.html",
            faces=faces,
            message=f"Imagen analizada correctamente. Edad: {age}, Género: {gender}, Emoción: {emotion}",
            error=None
        )

    except Exception as e:
        conn = get_connection()
        with conn.cursor() as cur:
            cur.execute("""
                SELECT id, file_name, file_path, age, gender, emotion, created_at
                FROM faces
                ORDER BY id DESC
            """)
            faces = cur.fetchall()
        conn.close()

        return render_template("index.html", faces=faces, message=None, error=f"Error al analizar la imagen: {str(e)}")

@app.route("/faces", methods=["GET"])
def list_faces():
    conn = get_connection()
    with conn.cursor() as cur:
        cur.execute("""
            SELECT id, file_name, file_path, age, gender, emotion, created_at
            FROM faces
            ORDER BY id DESC
        """)
        rows = cur.fetchall()
    conn.close()
    return jsonify(rows)

if __name__ == "__main__":
    init_db()
    app.run(host="0.0.0.0", port=5000, debug=True)