-- seed_sample_exams.sql
-- Sample exams for the 4 remaining master subjects (PPKn, B.Indo, IPA, IPS),
-- authored by the real demo teachers, then wired into per-subject programs
-- (mirroring the existing "Program Matematika Kelas 10 Semester 1" pattern).
--
-- Idempotent: keyed on (tenant, exam title) — re-running wipes and reinserts
-- the exam's sections/questions/options (authoritative seed, same policy as
-- seedBlueprintTemplates), upserts the program, and dedupes items/assignments.
--
-- Run: docker exec -i morfoschools-postgres-1 psql -U morfoschools -d morfoschools -f - < backend/scripts/seed_sample_exams.sql

BEGIN;

DO $$
DECLARE
  v_tenant UUID := 'd0000000-0000-0000-0000-000000000001';
  v_teacher UUID; v_subject UUID;
  v_exam UUID; v_section UUID;
  v_prog UUID; v_sec UUID; v_q UUID;
  v_year UUID;
BEGIN
  SELECT id INTO v_year FROM academic_years WHERE tenant_id = v_tenant AND code = '2025/2026';

  -- ==========================================================================
  -- 1) PTS Pendidikan Pancasila Kelas 10 — Pancasila & UUD NRI 1945 (Tia Pratiwi)
  -- ==========================================================================
  SELECT id INTO v_teacher FROM users WHERE email = 'tia.pratiwi@morfoschools.local' AND status != 'archived';
  SELECT id INTO v_subject FROM subjects WHERE tenant_id = v_tenant AND code = 'pendidikan-pancasila';

  SELECT id INTO v_exam FROM exams WHERE tenant_id = v_tenant AND title = 'PTS Pendidikan Pancasila Kelas 10 Semester 1';
  IF v_exam IS NULL THEN
    INSERT INTO exams (tenant_id, title, description, subject_id, exam_type, duration_minutes, max_score, passing_score, status, grade_level, owner_user_id, created_by, published_at)
    VALUES (v_tenant, 'PTS Pendidikan Pancasila Kelas 10 Semester 1',
            'Penilaian tengah semester: kedudukan Pancasila sebagai dasar negara, hakikat bangsa dan negara, serta ketentuan UUD NRI Tahun 1945 (Bab 1–2).',
            v_subject, 'midterm', 90, 100, 70, 'published', '10', v_teacher, v_teacher, now())
    RETURNING id INTO v_exam;
  ELSE
    DELETE FROM exam_questions WHERE exam_id = v_exam;
    DELETE FROM exam_sections WHERE exam_id = v_exam;
    UPDATE exams SET description = 'Penilaian tengah semester: kedudukan Pancasila sebagai dasar negara, hakikat bangsa dan negara, serta ketentuan UUD NRI Tahun 1945 (Bab 1–2).', subject_id = v_subject, exam_type = 'midterm', duration_minutes = 90, status = 'published', updated_at = now() WHERE id = v_exam;
  END IF;
  INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order) VALUES (v_tenant, v_exam, 'Section 1', 0) RETURNING id INTO v_section;

  -- Bagian A: Pilihan Ganda (10 x 5 poin)
  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Menurut Ernest Renan, bangsa (nation) terbentuk terutama karena dasar...',
    'Renan menekankan kehendak bersama (le concours des volontes) untuk hidup dan bersatu.', 5, 0) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Kesamaan darah dan keturunan','Keinginan bersatu (le concours des volontes)','Kesamaan bahasa dan agama','Persamaan letak geografis','Kesamaan nasib sejarah']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Unsur konstitutif (pembentuk) suatu negara menurut hukum internasional adalah...',
    'Rakyat, wilayah, dan pemerintah yang berdaulat merupakan tiga unsur konstitutif.', 5, 1) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Rakyat, wilayah, dan pemerintah yang berdaulat','Rakyat, wilayah, dan pengakuan negara lain','Pemerintah, pengakuan, dan penduduk','Wilayah, pengakuan, dan kekayaan alam','Rakyat, bahasa, dan wilayah']::text[],
    ARRAY[true,false,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kedudukan Pancasila sebagai dasar negara berarti Pancasila menjadi...',
    'Sebagai dasar negara, Pancasila menjadi sumber dari segala sumber hukum.', 5, 2) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Lambang negara dan semboyan bangsa','Filsafat hidup yang diterapkan pemimpin saja','Sumber dari segala sumber hukum','Dasar pembentukan pemerintahan daerah','Pedoman upacara kenegaraan']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Pemerintah memberikan bansos kepada warga yang terdampak bencana. Penerapan nilai Pancasila yang paling tepat adalah sila ke-...',
    'Bantuan sosial mencerminkan keadilan sosial bagi seluruh rakyat Indonesia (sila kelima).', 5, 3) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Pertama','Kedua','Ketiga','Keempat','Kelima']::text[],
    ARRAY[false,false,false,false,true]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kalimat "Atas berkat rahmat Allah Yang Maha Kuasa dan dengan didorongkan oleh keinginan luhur..." terdapat pada pembukaan UUD NRI 1945 alinea ke-...',
    'Alinea ketiga berisi motivasi spiritual kemerdekaan Indonesia.', 5, 4) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Pertama','Kedua','Ketiga','Keempat','Akhir batang tubuh']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Warga negara Indonesia memperoleh kewarganegaraan terutama dengan asas...',
    'Indonesia menerapkan ius sanguinis (keturunan) yang diperkuat ius soli terbatas.', 5, 5) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Ius soli murni','Ius sanguinis dan ius soli terbatas','Ius domicilii','Ius necessitatis','Naturalisasi penuh']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kekuasaan untuk melaksanakan undang-undang dan menyelenggarakan pemerintahan negara menurut UUD NRI 1945 berada di tangan...',
    'Kekuasaan eksekutif dipegang oleh Presiden selaku kepala pemerintahan.', 5, 6) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['DPR','Presiden','MA','BPK','DPD']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Setelah amandemen UUD NRI 1945, MPR berwenang untuk...',
    'Pasca amandemen, MPR bertugas melantik presiden dan wakil presiden berdasarkan hasil pemilu.', 5, 7) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Memilih presiden dan wakil presiden','Melantik presiden dan wakil presiden','Mengawasi pelaksanaan APBN','Menetapkan GBHN','Menyusun rancangan undang-undang']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kelompok lembaga negara yang menjalankan kekuasaan kehakiman (yudikatif) adalah...',
    'MA, MK, dan KY adalah pelaku kekuasaan kehakiman menurut UUD NRI 1945.', 5, 8) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['DPR, DPD, dan MPR','Presiden dan wakil presiden','MA, MK, dan KY','BPK dan Komisi Yudisial sekaligus','Kementerian dan lembaga nonstruktural']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Hak warga negara untuk menyampaikan pendapat di muka umum dijamin dalam UUD NRI 1945 pasal...',
    'Pasal 28E ayat (3) menjamin kebebasan berserikat, berkumpul, dan mengeluarkan pendapat.', 5, 9) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Pasal 27 ayat (1)','Pasal 28E ayat (3)','Pasal 30 ayat (1)','Pasal 33 ayat (3)','Pasal 24B ayat (1)']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  -- Bagian B: Uraian (5 x 10 poin)
  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan tiga nilai yang terkandung dalam sila-sila Pancasila dan berikan satu contoh penerapannya dalam kehidupan bermasyarakat untuk masing-masing nilai!',
    'Murid menunjukkan pemahaman nilai ketuhanan, kemanusiaan, persatuan, kerakyatan, atau keadilan beserta contoh penerapan yang relevan.', 10, 10);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Uraikan pembagian kekuasaan negara menurut UUD NRI 1945 secara horizontal beserta contoh lembaga pelaksananya!',
    'Menjawab enam kekuasaan: eksekutif (Presiden), legislatif (DPR, DPD, MPR), yudikatif (MA, MK, KY), eksaminatif (BPK), konstitutif (MPR), dan moneter (BI).', 10, 11);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Analisislah satu kebijakan publik yang mencerminkan penerapan sila ke-3 Pancasila di lingkungan sekolah atau masyarakatmu!',
    'Menilai kemampuan menganalisis: kebijakan yang memperkuat persatuan (gotong royong, toleransi) dengan argumen logis dan contoh konkret.', 10, 12);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan fungsi Badan Pemeriksa Keuangan (BPK) dalam sistem ketatanegaraan Indonesia!',
    'BPK memeriksa pengelolaan dan tanggung jawab keuangan negara, bebas dan mandiri, hasilnya diserahkan kepada DPR, DPD, dan DPRD sesuai kewenangannya.', 10, 13);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Mengapa Pancasila disebut sebagai sumber dari segala sumber hukum? Jelaskan dengan disertai dasar hukumnya!',
    'Pancasila adalah sumber segala sumber hukum karena menjadi cita hukum dan dasar moral penyusunan norma; ditegaskan dalam Ketetapan MPR dan Pasal 2 UU 12/2011.', 10, 14);

  -- Program Pendidikan Pancasila Kelas 10 Semester 1 + assign exam
  SELECT id INTO v_prog FROM programs WHERE tenant_id = v_tenant AND title = 'Program Pendidikan Pancasila Kelas 10 Semester 1';
  IF v_prog IS NULL THEN
    INSERT INTO programs (tenant_id, title, description, kind, status, academic_year_id, subject_id, grade_level, created_by, owner_user_id, published_at)
    VALUES (v_tenant, 'Program Pendidikan Pancasila Kelas 10 Semester 1',
            'Paket pembelajaran Pendidikan Pancasila kelas X: materi, ulangan harian, dan PTS semester ganjil.', 'regular', 'published',
            v_year, v_subject, '10', v_teacher, v_teacher, now()) RETURNING id INTO v_prog;
  END IF;
  SELECT id INTO v_sec FROM program_sections WHERE program_id = v_prog ORDER BY sort_order LIMIT 1;
  IF v_sec IS NULL THEN
    INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode) VALUES (v_tenant, v_prog, 'Pancasila dan UUD NRI 1945', 0, 'sequential') RETURNING id INTO v_sec;
  END IF;
  INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required)
  VALUES (v_tenant, v_prog, v_sec, 'exam', v_exam, 0, true)
  ON CONFLICT (tenant_id, program_id, item_type, item_id) DO NOTHING;
  INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by, auto_enroll, status)
  SELECT v_tenant, v_prog, 'class_section', cs.id, v_teacher, true, 'active'
  FROM class_sections cs WHERE cs.tenant_id = v_tenant AND cs.name = 'X-A' AND cs.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM program_assignments pa WHERE pa.program_id = v_prog AND pa.target_type = 'class_section' AND pa.target_id = cs.id);

  -- ==========================================================================
  -- 2) Ulangan Harian Bahasa Indonesia — Teks Laporan Hasil Observasi (Dedi Kurniawan)
  -- ==========================================================================
  SELECT id INTO v_teacher FROM users WHERE email = 'dedi.kurniawan@morfoschools.local' AND status != 'archived';
  SELECT id INTO v_subject FROM subjects WHERE tenant_id = v_tenant AND code = 'bahasa-indonesia';

  SELECT id INTO v_exam FROM exams WHERE tenant_id = v_tenant AND title = 'Ulangan Harian Teks Laporan Hasil Observasi';
  IF v_exam IS NULL THEN
    INSERT INTO exams (tenant_id, title, description, subject_id, exam_type, duration_minutes, max_score, passing_score, status, grade_level, owner_user_id, created_by, published_at)
    VALUES (v_tenant, 'Ulangan Harian Teks Laporan Hasil Observasi',
            'Ulangan harian struktur, kaidah kebahasaan, dan isi teks laporan hasil observasi kelas X.',
            v_subject, 'daily', 60, 100, 70, 'published', '10', v_teacher, v_teacher, now())
    RETURNING id INTO v_exam;
  ELSE
    DELETE FROM exam_questions WHERE exam_id = v_exam;
    DELETE FROM exam_sections WHERE exam_id = v_exam;
    UPDATE exams SET description = 'Ulangan harian struktur, kaidah kebahasaan, dan isi teks laporan hasil observasi kelas X.', subject_id = v_subject, exam_type = 'daily', duration_minutes = 60, status = 'published', updated_at = now() WHERE id = v_exam;
  END IF;
  INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order) VALUES (v_tenant, v_exam, 'Section 1', 0) RETURNING id INTO v_section;

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Teks laporan hasil observasi adalah teks yang...',
    'LHO menyajikan informasi hasil pengamatan secara sistematis, objektif, dan faktual.', 5, 0) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['berisi imajinasi penulis tentang suatu objek','menyajikan hasil pengamatan secara sistematis dan objektif','menceritakan pengalaman pribadi penulis secara kronologis','mengajak pembaca melakukan sesuatu dengan bujukan','menyampaikan pendapat subjektif penulis tentang isu']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Urutan struktur teks laporan hasil observasi yang benar adalah...',
    'Struktur LHO: pernyataan umum, deskripsi bagian, dan deskripsi manfaat.', 5, 1) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Orientasi, komplikasi, resolusi','Pernyataan umum, deskripsi bagian, deskripsi manfaat','Abstraksi, orientasi, krisis, koda','Pembuka, isi, simpulan, saran','Deskripsi manfaat, pernyataan umum, deskripsi bagian']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kalimat berikut yang termasuk definisi umum dalam LHO adalah...',
    'Definisi umum memaparkan pengertian objek secara umum, faktual, dan jelas.', 5, 2) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Harimau sumatera memiliki corak belang yang khas','Kucing adalah mamalia karnivora yang banyak dipelihara manusia','Kucing jantan biasanya lebih besar daripada kucing betina','Makanan utama kucing adalah daging dan ikan','Kucing tidur sekitar 12 sampai 16 jam setiap hari']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Bagian teks LHO yang memerinci objek berdasarkan klasifikasinya disebut...',
    'Deskripsi bagian memerinci bagian-bagian objek, termasuk hasil klasifikasi dan deskripsinya.', 5, 3) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Pernyataan umum','Deskripsi manfaat','Deskripsi bagian','Simpulan','Orientasi']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kaidah kebahasaan yang menonjol dalam teks laporan hasil observasi adalah penggunaan...',
    'LHO banyak menggunakan kata kerja material dan relasional, konjungsi, serta istilah teknis.', 5, 4) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['kata kerja material, kata kerja relasional, dan istilah teknis','kalimat persuasif dan kata ajakan','kata ganti orang pertama dan kedua','majas hiperbola dan personifikasi','kata seru dan kalimat seruan']::text[],
    ARRAY[true,false,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Perbedaan utama teks laporan hasil observasi dengan teks deskripsi adalah...',
    'LHO bersifat objektif dan umum, sedangkan deskripsi bersifat subjektif dan khusus sesuai pengalaman penulis.', 5, 5) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['LHO bersifat objektif dan umum, deskripsi subjektif dan khusus','LHO hanya berisi imajinasi, deskripsi berisi fakta','LHO ditulis untuk hiburan, deskripsi untuk data ilmiah','Tidak ada perbedaan antara keduanya','LHO bersifat subjektif, deskripsi objektif dan umum']::text[],
    ARRAY[true,false,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Manfaat teks laporan hasil observasi bagi pembaca adalah...',
    'LHO memberi informasi faktual yang bermanfaat untuk memahami atau mengambil keputusan tentang objek.', 5, 6) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['menghibur pembaca dengan cerita menarik','memberikan informasi faktual untuk memahami objek','membujuk pembaca membeli produk tertentu','menghidupkan imajinasi pembaca dengan majas','menggambarkan suasana hati penulis']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kalimat "Daun kucing-kucingan berdaun majemuk menyirip" termasuk kalimat...',
    'Verba material menunjukkan tindakan atau peristiwa yang dilakukan objek.', 5, 7) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['kalimat definisi','kalimat persuasif','kalimat berverba material','kalimat kompleks sebab-akibat','kalimat imperatif']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Objek yang tepat untuk dijadikan laporan hasil observasi adalah...',
    'LHO mengamati objek yang konkret, nyata, dan dapat diamati secara langsung.', 5, 8) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['perasaan kecewa seseorang','keindahan lagu dalam angan','ekosistem hutan bakau di pesisir','cerita rakyat yang turun-temurun','mimpi seseorang di malam hari']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Konjungsi yang sering digunakan dalam teks laporan hasil observasi secara berurutan adalah...',
    'Konjungsi kronologis atau penambahan seperti dan, serta, kemudian, selanjutnya banyak dipakai.', 5, 9) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['tetapi, melainkan, padahal','dan, serta, kemudian, selanjutnya','atau, apakah, maupun','jika, seandainya, andaikata','karena, sehingga, oleh karena itu']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan struktur teks laporan hasil observasi dan berikan contoh kalimat untuk masing-masing bagian!',
    'Murid menyebut pernyataan umum, deskripsi bagian, deskripsi manfaat dan memberi contoh kalimat yang sesuai.', 10, 10);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Bandingkan teks laporan hasil observasi dengan teks deskripsi dari segi isi, tujuan, dan kebahasaan!',
    'Menilai kemampuan membandingkan: objektif-subjektif, fakta vs kesan, dan ciri kebahasaan masing-masing.', 10, 11);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Buatlah kerangka teks laporan hasil observasi tentang lingkungan sekolahmu yang terdiri atas tiga bagian struktur!',
    'Kerangka memuat pernyataan umum, rincian bagian (gedung, fasilitas, kebersihan), dan manfaat; poin-poin saja cukup.', 10, 12);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Tuliskan dan jelaskan tiga kaidah kebahasaan yang dominan dalam teks laporan hasil observasi beserta contohnya!',
    'Contoh: verba material/relasional, konjungsi kronologis, istilah teknis; masing-masing diberi contoh kalimat.', 10, 13);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Mengapa teks laporan hasil observasi harus bersifat objektif dan tidak memihak? Jelaskan pengaruhnya terhadap kepercayaan pembaca!',
    'Objektivitas menjamin data dapat dipertanggungjawabkan, mengurangi bias, dan meningkatkan kredibilitas laporan.', 10, 14);

  SELECT id INTO v_prog FROM programs WHERE tenant_id = v_tenant AND title = 'Program Bahasa Indonesia Kelas 10 Semester 1';
  IF v_prog IS NULL THEN
    INSERT INTO programs (tenant_id, title, description, kind, status, academic_year_id, subject_id, grade_level, created_by, owner_user_id, published_at)
    VALUES (v_tenant, 'Program Bahasa Indonesia Kelas 10 Semester 1',
            'Paket pembelajaran Bahasa Indonesia kelas X: teks laporan hasil observasi, eksposisi, dan anekdot.', 'regular', 'published',
            v_year, v_subject, '10', v_teacher, v_teacher, now()) RETURNING id INTO v_prog;
  END IF;
  SELECT id INTO v_sec FROM program_sections WHERE program_id = v_prog ORDER BY sort_order LIMIT 1;
  IF v_sec IS NULL THEN
    INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode) VALUES (v_tenant, v_prog, 'Teks Laporan Hasil Observasi', 0, 'sequential') RETURNING id INTO v_sec;
  END IF;
  INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required)
  VALUES (v_tenant, v_prog, v_sec, 'exam', v_exam, 0, true)
  ON CONFLICT (tenant_id, program_id, item_type, item_id) DO NOTHING;
  INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by, auto_enroll, status)
  SELECT v_tenant, v_prog, 'class_section', cs.id, v_teacher, true, 'active'
  FROM class_sections cs WHERE cs.tenant_id = v_tenant AND cs.name = 'X-A' AND cs.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM program_assignments pa WHERE pa.program_id = v_prog AND pa.target_type = 'class_section' AND pa.target_id = cs.id);

  -- ==========================================================================
  -- 3) Ulangan Harian IPA — Pengukuran dan Besaran (Sri Wahyuni)
  -- ==========================================================================
  SELECT id INTO v_teacher FROM users WHERE email = 'sri.wahyuni@morfoschools.local' AND status != 'archived';
  SELECT id INTO v_subject FROM subjects WHERE tenant_id = v_tenant AND code = 'ilmu-pengetahuan-alam';

  SELECT id INTO v_exam FROM exams WHERE tenant_id = v_tenant AND title = 'Ulangan Harian Pengukuran dan Besaran';
  IF v_exam IS NULL THEN
    INSERT INTO exams (tenant_id, title, description, subject_id, exam_type, duration_minutes, max_score, passing_score, status, grade_level, owner_user_id, created_by, published_at)
    VALUES (v_tenant, 'Ulangan Harian Pengukuran dan Besaran',
            'Ulangan harian besaran, satuan, alat ukur, dan pengukuran kelas X kurikulum merdeka.',
            v_subject, 'quiz', 60, 100, 70, 'published', '10', v_teacher, v_teacher, now())
    RETURNING id INTO v_exam;
  ELSE
    DELETE FROM exam_questions WHERE exam_id = v_exam;
    DELETE FROM exam_sections WHERE exam_id = v_exam;
    UPDATE exams SET description = 'Ulangan harian besaran, satuan, alat ukur, dan pengukuran kelas X kurikulum merdeka.', subject_id = v_subject, exam_type = 'quiz', duration_minutes = 60, status = 'published', updated_at = now() WHERE id = v_exam;
  END IF;
  INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order) VALUES (v_tenant, v_exam, 'Section 1', 0) RETURNING id INTO v_section;

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kelompok besaran pokok yang benar adalah...',
    'Besaran pokok: panjang, massa, waktu, suhu, kuat arus, intensitas cahaya, dan jumlah zat.', 5, 0) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Panjang, luas, dan volume','Massa, waktu, dan kecepatan','Panjang, massa, dan suhu','Kecepatan, gaya, dan energi','Volume, massa jenis, dan tekanan']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Satuan SI untuk besaran massa adalah...',
    'Satuan SI massa adalah kilogram (kg), bukan gram.', 5, 1) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['gram','kilogram','newton','liter','pon']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Alat ukur panjang yang memiliki ketelitian 0,01 cm adalah...',
    'Jangka sorong memiliki ketelitian 0,01 cm; mikrometer sekrup 0,001 cm.', 5, 2) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Mistar','Jangka sorong','Mikrometer sekrup','Rol meter','Penggaris segitiga']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kelompok besaran turunan adalah...',
    'Kecepatan, gaya, energi, dan tekanan merupakan besaran yang diturunkan dari besaran pokok.', 5, 3) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Panjang, massa, dan waktu','Suhu, kuat arus, dan intensitas cahaya','Kecepatan, gaya, dan energi','Jumlah zat dan massa','Panjang, kecepatan, dan waktu']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Hasil konversi 2,5 km sama dengan...',
    '1 km = 1000 m, sehingga 2,5 km = 2500 m.', 5, 4) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['250 m','2.500 cm','2.500 m','25.000 m','250.000 cm']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Pengukuran dengan mistar memiliki ketelitian sampai...',
    'Mistar memiliki skala terkecil 1 mm = 0,1 cm.', 5, 5) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['1 cm','0,5 cm','0,1 cm','0,01 cm','0,001 cm']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Sebuah benda bermassa 540 g dan volumenya 200 cm3. Massa jenis benda tersebut dalam kg/m3 adalah...',
    'rho = m/V = 540 g / 200 cm3 = 2,7 g/cm3 = 2700 kg/m3.', 5, 6) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['27 kg/m3','270 kg/m3','2.700 kg/m3','27.000 kg/m3','0,0027 kg/m3']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Membandingkan suatu besaran dengan satuan baku yang ditetapkan disebut...',
    'Membandingkan besaran dengan satuan baku merupakan hakikat pengukuran.', 5, 7) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Mengestimasi','Mengonversi','Menaksir','Mengukur','Menghitung']::text[],
    ARRAY[false,false,false,true,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Besaran yang hanya memiliki nilai tanpa arah disebut besaran...',
    'Besaran skalar hanya memiliki nilai (contoh: massa, waktu, suhu).', 5, 8) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Vektor','Skalar','Turunan','Pokok','Dimensi']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Waktu 1,5 jam setara dengan...',
    '1 jam = 3600 s, sehingga 1,5 jam = 5400 s.', 5, 9) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['900 s','5.400 s','9.000 s','54.000 s','150 s']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan perbedaan besaran pokok dan besaran turunan, kemudian berikan tiga contoh masing-masing beserta satuannya dalam SI!',
    'Besaran pokok berdiri sendiri (panjang m, massa kg, waktu s, suhu K, kuat arus A, intensitas cahaya cd, jumlah zat mol); turunan diturunkan dari pokok.', 10, 10);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Sebuah kubus memiliki massa 810 gram dan panjang rusuk 3 cm. Hitunglah massa jenis kubus tersebut dalam satuan kg/m3!',
    'Volume kubus = 27 cm3; rho = 810/27 = 30 g/cm3 = 30.000 kg/m3.', 10, 11);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan langkah-langkah membaca hasil pengukuran dengan jangka sorong dan mikrometer sekrup!',
    'Jangka sorong: baca skala utama, lalu tambahkan skala nonius yang berimpit x ketelitian 0,01 cm. Mikrometer: skala utama + skala putar x 0,001 cm.', 10, 12);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Mengapa pengukuran berulang lebih baik daripada pengukuran tunggal? Jelaskan dengan konsep ketidakpastian!',
    'Pengukuran berulang meminimalkan kesalahan acak, hasil akhir dirata-rata, dan ketidakpastian dihitung dari simpangan baku.', 10, 13);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Konversikan satuan berikut: a) 0,25 jam ke sekon, b) 2,4 ton ke kilogram, c) 500 cm2 ke m2!',
    'a) 900 s; b) 2400 kg; c) 0,05 m2.', 10, 14);

  SELECT id INTO v_prog FROM programs WHERE tenant_id = v_tenant AND title = 'Program IPA Kelas 10 Semester 1';
  IF v_prog IS NULL THEN
    INSERT INTO programs (tenant_id, title, description, kind, status, academic_year_id, subject_id, grade_level, created_by, owner_user_id, published_at)
    VALUES (v_tenant, 'Program IPA Kelas 10 Semester 1',
            'Paket pembelajaran IPA kelas X: pengukuran, zat dan perubahannya, serta energi dan perubahannya.', 'regular', 'published',
            v_year, v_subject, '10', v_teacher, v_teacher, now()) RETURNING id INTO v_prog;
  END IF;
  SELECT id INTO v_sec FROM program_sections WHERE program_id = v_prog ORDER BY sort_order LIMIT 1;
  IF v_sec IS NULL THEN
    INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode) VALUES (v_tenant, v_prog, 'Pengukuran dan Besaran', 0, 'sequential') RETURNING id INTO v_sec;
  END IF;
  INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required)
  VALUES (v_tenant, v_prog, v_sec, 'exam', v_exam, 0, true)
  ON CONFLICT (tenant_id, program_id, item_type, item_id) DO NOTHING;
  INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by, auto_enroll, status)
  SELECT v_tenant, v_prog, 'class_section', cs.id, v_teacher, true, 'active'
  FROM class_sections cs WHERE cs.tenant_id = v_tenant AND cs.name = 'X-A' AND cs.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM program_assignments pa WHERE pa.program_id = v_prog AND pa.target_type = 'class_section' AND pa.target_id = cs.id);

  -- ==========================================================================
  -- 4) Ulangan Harian IPS — Interaksi Sosial dan Lembaga Sosial (Bayu Saputra)
  -- ==========================================================================
  SELECT id INTO v_teacher FROM users WHERE email = 'bayu.saputra@morfoschools.local' AND status != 'archived';
  SELECT id INTO v_subject FROM subjects WHERE tenant_id = v_tenant AND code = 'ilmu-pengetahuan-sosial';

  SELECT id INTO v_exam FROM exams WHERE tenant_id = v_tenant AND title = 'Ulangan Harian Interaksi Sosial dan Lembaga Sosial';
  IF v_exam IS NULL THEN
    INSERT INTO exams (tenant_id, title, description, subject_id, exam_type, duration_minutes, max_score, passing_score, status, grade_level, owner_user_id, created_by, published_at)
    VALUES (v_tenant, 'Ulangan Harian Interaksi Sosial dan Lembaga Sosial',
            'Ulangan harian interaksi sosial, sosialisasi, dan lembaga sosial kelas X.',
            v_subject, 'quiz', 60, 100, 70, 'published', '10', v_teacher, v_teacher, now())
    RETURNING id INTO v_exam;
  ELSE
    DELETE FROM exam_questions WHERE exam_id = v_exam;
    DELETE FROM exam_sections WHERE exam_id = v_exam;
    UPDATE exams SET description = 'Ulangan harian interaksi sosial, sosialisasi, dan lembaga sosial kelas X.', subject_id = v_subject, exam_type = 'quiz', duration_minutes = 60, status = 'published', updated_at = now() WHERE id = v_exam;
  END IF;
  INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order) VALUES (v_tenant, v_exam, 'Section 1', 0) RETURNING id INTO v_section;

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Interaksi sosial adalah hubungan timbal balik antara individu dengan individu, individu dengan kelompok, atau antar kelompok yang saling...',
    'Interaksi sosial mensyaratkan hubungan timbal balik yang saling memengaruhi.', 5, 0) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Memengaruhi satu arah','Memengaruhi satu sama lain','Bersaing secara ekonomi','Menghindari satu sama lain','Bergantung pada alam']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Syarat terjadinya interaksi sosial adalah adanya...',
    'Interaksi sosial terjadi apabila terdapat kontak sosial dan komunikasi.', 5, 1) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Kontak sosial dan komunikasi','Status sosial dan peran','Kesamaan latar belakang keluarga','Tempat tinggal yang berdekatan','Kesamaan pekerjaan']::text[],
    ARRAY[true,false,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Dua siswa berbincang langsung di kantin sambil bertatap muka. Contoh ini menunjukkan...',
    'Kontak sosial primer terjadi secara langsung tatap muka.', 5, 2) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Kontak sosial sekunder langsung','Kontak sosial primer','Kontak sosial sekunder tidak langsung','Akulturasi sosial','Kompetisi sosial']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Seorang anak meniru gaya bicara idolanya. Faktor pendorong interaksi sosial yang berperan adalah...',
    'Imitasi adalah tindakan meniru orang lain yang dianggap sebagai panutan.', 5, 3) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Sugesti','Identifikasi','Imitasi','Motivasi','Empati']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Bentuk interaksi sosial yang bersifat asosiatif adalah...',
    'Kerja sama, akomodasi, asimilasi, dan akulturasi termasuk bentuk asosiatif.', 5, 4) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Persaingan dan kontravensi','Akomodasi dan kerja sama','Konflik dan pertikaian','Persaingan dan konflik','Kontravensi dan pertikaian']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Warga membersihkan selokan secara bersama-sama setiap minggu. Bentuk kerja sama yang dilakukan adalah...',
    'Gotong royong membersihkan lingkungan adalah bentuk kerja sama spontan di masyarakat.', 5, 5) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Kerja sama kontrak','Kerja sama kooptasi','Kerja sama gotong royong','Bargaining','Koalisi politik']::text[],
    ARRAY[false,false,true,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Dua kelompok bertikai berunding dengan bantuan pihak ketiga untuk mencapai kesepakatan. Penyelesaian ini disebut...',
    'Mediasi dilakukan dengan bantuan pihak ketiga yang netral.', 5, 6) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Arbitrase','Mediasi','Konsiliasi','Toleransi','Ajudikasi']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Lembaga sosial adalah sistem norma yang dibentuk untuk...',
    'Lembaga sosial terbentuk untuk memenuhi kebutuhan pokok masyarakat secara teratur.', 5, 7) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['mengatur kepentingan penguasa','memenuhi kebutuhan pokok masyarakat','memperkaya sebagian kelompok','melestarikan tradisi lama saja','mengendalikan harga pasar']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Fungsi afeksi dalam lembaga keluarga berarti keluarga berperan...',
    'Fungsi afeksi: keluarga memberikan kasih sayang dan perlindungan emosional.', 5, 8) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['memberikan pendidikan formal','memberi kasih sayang dan perlindungan emosional','memproduksi barang kebutuhan','menjaga keamanan lingkungan','menyediakan lapangan kerja']::text[],
    ARRAY[false,true,false,false,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'multiple_choice',
    'Kegiatan produksi, distribusi, dan konsumsi merupakan fungsi dari lembaga...',
    'Lembaga ekonomi mengatur kegiatan produksi, distribusi, dan konsumsi.', 5, 9) RETURNING id INTO v_q;
  INSERT INTO exam_question_options (tenant_id, question_id, content, is_correct, sort_order)
  SELECT v_tenant, v_q, o.c, o.b, o.n-1 FROM unnest(
    ARRAY['Politik','Pendidikan','Keluarga','Ekonomi','Agama']::text[],
    ARRAY[false,false,false,true,false]::boolean[]) WITH ORDINALITY AS o(c,b,n);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan dua syarat terjadinya interaksi sosial dan berikan contoh nyata masing-masing!',
    'Kontak sosial (primer/sekunder) dan komunikasi (verbal/nonverbal); contoh harus relevan dan nyata.', 10, 10);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Bedakan bentuk interaksi sosial asosiatif dan disosiatif, kemudian berikan dua contoh masing-masing!',
    'Asosiatif: kerja sama, akomodasi, asimilasi, akulturasi. Disosiatif: persaingan, kontravensi, pertikaian/konflik.', 10, 11);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Jelaskan tiga fungsi lembaga pendidikan bagi peserta didik dan masyarakat!',
    'Transfer pengetahuan, sosialisasi nilai, mobilitas sosial, pengembangan potensi, dan seleksi tenaga kerja.', 10, 12);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Analisislah peran lembaga politik dalam kehidupan bermasyarakat dan bernegara di Indonesia!',
    'Menghasilkan aturan hukum, mengatur kekuasaan, sosialisasi politik, dan mewadahi partisipasi warga negara.', 10, 13);

  INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, explanation, points, sort_order) VALUES (v_tenant, v_exam, v_section, 'essay',
    'Berikan masing-masing satu contoh akulturasi dan asimilasi budaya di Indonesia beserta penjelasannya!',
    'Contoh akulturasi: candi perpaduan Hindu-Jawa. Asimilasi: pembauran dua budaya menjadi budaya baru tanpa ciri asli.', 10, 14);

  SELECT id INTO v_prog FROM programs WHERE tenant_id = v_tenant AND title = 'Program IPS Kelas 10 Semester 1';
  IF v_prog IS NULL THEN
    INSERT INTO programs (tenant_id, title, description, kind, status, academic_year_id, subject_id, grade_level, created_by, owner_user_id, published_at)
    VALUES (v_tenant, 'Program IPS Kelas 10 Semester 1',
            'Paket pembelajaran IPS kelas X: interaksi sosial, lembaga sosial, dan perubahan sosial.', 'regular', 'published',
            v_year, v_subject, '10', v_teacher, v_teacher, now()) RETURNING id INTO v_prog;
  END IF;
  SELECT id INTO v_sec FROM program_sections WHERE program_id = v_prog ORDER BY sort_order LIMIT 1;
  IF v_sec IS NULL THEN
    INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode) VALUES (v_tenant, v_prog, 'Interaksi Sosial dan Lembaga Sosial', 0, 'sequential') RETURNING id INTO v_sec;
  END IF;
  INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required)
  VALUES (v_tenant, v_prog, v_sec, 'exam', v_exam, 0, true)
  ON CONFLICT (tenant_id, program_id, item_type, item_id) DO NOTHING;
  INSERT INTO program_assignments (tenant_id, program_id, target_type, target_id, assigned_by, auto_enroll, status)
  SELECT v_tenant, v_prog, 'class_section', cs.id, v_teacher, true, 'active'
  FROM class_sections cs WHERE cs.tenant_id = v_tenant AND cs.name = 'X-A' AND cs.status = 'active'
  AND NOT EXISTS (SELECT 1 FROM program_assignments pa WHERE pa.program_id = v_prog AND pa.target_type = 'class_section' AND pa.target_id = cs.id);

END $$;

COMMIT;