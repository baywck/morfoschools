#!/usr/bin/env python3
"""Semantic backend API smoke tests for Morfoschools.

Requires a running backend seeded with dev credentials.
Defaults:
  BASE_URL=http://localhost:18080
  E2E_EMAIL=admin@morfoschools.local
  E2E_PASSWORD=admin123

This intentionally uses only stdlib so it can run in minimal CI/dev shells.
"""
from __future__ import annotations

import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from http.cookiejar import CookieJar
from typing import Any

BASE_URL = os.environ.get("BASE_URL", "http://localhost:18080").rstrip("/")
EMAIL = os.environ.get("E2E_EMAIL", "admin@morfoschools.local")
PASSWORD = os.environ.get("E2E_PASSWORD", "admin123")
TEACHER_EMAIL = os.environ.get("E2E_TEACHER_EMAIL", "teacher@morfoschools.local")
TEACHER_PASSWORD = os.environ.get("E2E_TEACHER_PASSWORD", "teacher123")


class APIError(Exception):
    def __init__(self, method: str, path: str, status: int, body: str):
        super().__init__(f"{method} {path} -> {status}: {body[:500]}")
        self.method = method
        self.path = path
        self.status = status
        self.body = body


class Client:
    def __init__(self, base_url: str):
        self.base_url = base_url
        self.cookies = CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.cookies))
        self.csrf = ""

    def request(self, method: str, path: str, payload: Any | None = None, csrf: bool = True, expect: tuple[int, ...] = (200,)) -> Any:
        data = None
        headers = {"Accept": "application/json"}
        if payload is not None:
            data = json.dumps(payload).encode("utf-8")
            headers["Content-Type"] = "application/json"
        if csrf and method.upper() not in {"GET", "HEAD", "OPTIONS"} and self.csrf:
            headers["X-CSRF-Token"] = self.csrf
        req = urllib.request.Request(self.base_url + path, data=data, headers=headers, method=method.upper())
        try:
            with self.opener.open(req, timeout=15) as res:
                status = res.getcode()
                raw = res.read().decode("utf-8")
        except urllib.error.HTTPError as e:
            status = e.code
            raw = e.read().decode("utf-8")
        if status not in expect:
            raise APIError(method, path, status, raw)
        if not raw:
            return None
        try:
            return json.loads(raw)
        except json.JSONDecodeError:
            return raw

    def login(self, email: str = EMAIL, password: str = PASSWORD) -> None:
        body = self.request("POST", "/api/v1/auth/login", {"email": email, "password": password}, csrf=False, expect=(200,))
        token = body.get("csrfToken") or body.get("data", {}).get("csrfToken")
        if not token:
            raise AssertionError(f"login response did not contain csrfToken: {body}")
        self.csrf = token


def data_id(body: Any) -> str:
    if isinstance(body, dict):
        if isinstance(body.get("data"), dict) and body["data"].get("id"):
            return str(body["data"]["id"])
        if body.get("id"):
            return str(body["id"])
    raise AssertionError(f"response did not include id: {body}")


def first_id(body: Any) -> str:
    rows = body.get("data") if isinstance(body, dict) else None
    if isinstance(rows, list) and rows:
        return str(rows[0]["id"])
    raise AssertionError(f"response did not include a non-empty data list: {body}")


def main() -> int:
    c = Client(BASE_URL)
    run_id = str(int(time.time()))
    print(f"BASE_URL {BASE_URL}")

    c.login()
    print("PASS login + csrf")

    # CSRF must be authoritative for unsafe requests.
    c.request("POST", "/api/v1/exams", {"title": "csrf should fail"}, csrf=False, expect=(403,))
    print("PASS csrf rejects unsafe request without token")

    exam = c.request("POST", "/api/v1/exams", {
        "title": f"E2E Semantic Exam {run_id}",
        "description": "created by backend semantic smoke",
        "examType": "quiz",
        "durationMinutes": 45,
        "maxScore": 100,
        "passingScore": 70,
    }, expect=(201,))
    exam_id = data_id(exam)
    section_id = exam.get("defaultSectionId") or exam.get("data", {}).get("defaultSectionId")
    if not section_id:
        sections = c.request("GET", f"/api/v1/exams/{exam_id}/sections")
        section_id = first_id(sections)
    print("PASS create exam + default section")

    users = c.request("GET", "/api/v1/users?search=teacher%40morfoschools.local")
    teacher_id = ""
    for row in users.get("data", []):
        if row.get("email") == "teacher@morfoschools.local":
            teacher_id = str(row["id"])
            break
    if not teacher_id:
        raise AssertionError(f"teacher demo user not found in /users response: {users}")
    collab = c.request("POST", f"/api/v1/exams/{exam_id}/collaborators", {
        "userId": teacher_id,
        "role": "viewer",
    }, expect=(201,))
    collab_id = data_id(collab)
    c.request("PATCH", f"/api/v1/exam-collaborators/{collab_id}", {"role": "editor"}, expect=(200,))
    listed_collabs = c.request("GET", f"/api/v1/exams/{exam_id}/collaborators")
    if not any(row.get("userId") == teacher_id and row.get("role") == "editor" for row in listed_collabs.get("collaborators", [])):
        raise AssertionError(f"updated collaborator not found: {listed_collabs}")
    teacher = Client(BASE_URL)
    teacher.login(TEACHER_EMAIL, TEACHER_PASSWORD)
    teacher.request("GET", f"/api/v1/exams/{exam_id}", expect=(200,))
    teacher.request("GET", "/api/v1/users?search=admin", expect=(403,))
    c.request("DELETE", f"/api/v1/exam-collaborators/{collab_id}", expect=(200,))
    teacher.request("GET", f"/api/v1/exams/{exam_id}", expect=(403, 404))
    print("PASS collaborator invite/update/list/remove + role access")

    stimulus = c.request("POST", "/api/v1/stimuli", {
        "title": f"E2E Stimulus {run_id}",
        "content": "Bacalah teks pendek ini untuk menjawab soal.",
        "source": "semantic-e2e",
        "lifecycle": "shared",
    }, expect=(201,))
    stimulus_id = data_id(stimulus)
    print("PASS create shared stimulus")

    group = c.request("POST", f"/api/v1/exams/{exam_id}/groups", {
        "sectionId": section_id,
        "stimulusId": stimulus_id,
        "sortOrder": 0,
    }, expect=(201,))
    group_id = data_id(group)
    print("PASS create question group with stimulus snapshot")

    question = c.request("POST", f"/api/v1/exams/{exam_id}/questions", {
        "sectionId": section_id,
        "groupId": group_id,
        "questionType": "multiple_choice",
        "content": "Apa gagasan utama teks?",
        "explanation": "Jawaban terbaik merangkum gagasan utama.",
        "points": 10,
        "sortOrder": 0,
        "scoringMode": "correct_one",
        "options": [
            {"content": "Gagasan utama teks", "isCorrect": True, "sortOrder": 0},
            {"content": "Detail yang tidak relevan A", "isCorrect": False, "sortOrder": 1},
            {"content": "Detail yang tidak relevan B", "isCorrect": False, "sortOrder": 2},
            {"content": "Detail yang tidak relevan C", "isCorrect": False, "sortOrder": 3},
            {"content": "Detail yang tidak relevan D", "isCorrect": False, "sortOrder": 4},
        ],
    }, expect=(201,))
    question_id = data_id(question)
    print("PASS create grouped multiple-choice question")

    c.request("POST", f"/api/v1/exams/{exam_id}/questions/move", {
        "questionId": question_id,
        "sectionId": section_id,
        "groupId": "",
        "sortOrder": 1,
    }, expect=(200,))
    print("PASS move question and clear group")

    c.request("PATCH", f"/api/v1/groups/{group_id}", {
        "titleSnapshot": f"Snapshot edited {run_id}",
        "bodySnapshot": "Snapshot body edited by semantic e2e.",
        "saveToLibrary": True,
    }, expect=(200,))
    print("PASS update question group snapshot + save to library")

    c.request("PATCH", f"/api/v1/stimuli/{stimulus_id}/archive", expect=(200,))
    print("PASS archive stimulus")

    c.request("PATCH", f"/api/v1/exams/{exam_id}/publish", expect=(200,))
    print("PASS publish exam")

    # Published exams must reject destructive section/group mutation paths.
    c.request("DELETE", f"/api/v1/groups/{group_id}", expect=(409,))
    print("PASS published exam rejects group delete")

    c.request("PATCH", f"/api/v1/exams/{exam_id}/archive", expect=(200,))
    c.request("PATCH", f"/api/v1/exams/{exam_id}/restore", expect=(200,))
    print("PASS archive + restore exam lifecycle")

    print("SUMMARY semantic backend smoke passed")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        print(f"FAIL {exc}", file=sys.stderr)
        raise SystemExit(1)
