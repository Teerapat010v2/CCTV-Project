'use strict';
// Language switch (Thai / English). The app is written in Thai; in English mode every Thai text that
// reaches the page (labels, buttons, placeholders, messages from the server) is translated here.
// Thai stays the source text, so nothing changes for Thai users. Your own data (camera names,
// usernames) is never touched: only phrases listed below are replaced.
(() => {
  const THAI = /[฀-๿]/;
  const saved = localStorage.giv_lang;
  const lang = saved === 'th' || saved === 'en' ? saved : ((navigator.language || '').toLowerCase().startsWith('th') ? 'th' : 'en');

  // Whole-text matches and phrases (phrases of 4+ Thai letters are also replaced inside longer text).
  const D = {
    // ---- navigation / shell
    'ดูสด': 'Live View', 'ย้อนหลัง': 'Playback', 'ดูย้อนหลัง': 'Playback', 'เหตุการณ์': 'Events', 'อุปกรณ์': 'Devices', 'พื้นที่': 'Sites',
    'ผู้ใช้': 'Users', 'ตั้งค่า': 'Settings', 'ตามเครื่อง': 'System', 'สว่าง': 'Light', 'มืด': 'Dark',
    'ในเครือข่าย (LAN)': 'Local network (LAN)', 'ออนไลน์': 'Online', 'ข้ามไปเนื้อหา': 'Skip to content', 'ให้ผู้ใช้ของคุณดูภาพผ่านเซิร์ฟเวอร์กลางได้': 'Let your users watch through the central server', 'เปิดแล้ว คนที่คุณให้สิทธิ์ลงชื่อเข้าใช้ที่เซิร์ฟเวอร์กลางจะดูภาพสดและย้อนหลังจากข้างนอกได้ ปิดไว้ผู้ให้บริการเห็นแค่สถานะว่ากล้องออนไลน์หรือไม่ ภาพผ่านเซิร์ฟเวอร์กลาง ผู้ให้บริการจึงเข้าถึงได้ในทางเทคนิค ควรเปิดเมื่อไว้ใจผู้ให้บริการ': 'When on, people you allow can sign in at the central server and watch live and recorded video from outside. When off, the provider sees only whether cameras are online. The video passes through the central server, so the provider can technically reach it; turn this on only if you trust the provider.', 'เปิดให้ดูภาพผ่านเซิร์ฟเวอร์กลางแล้ว': 'Watching through the central server is on', 'ปิดการดูภาพผ่านเซิร์ฟเวอร์กลางแล้ว': 'Watching through the central server is off', 'ล็อกหน้าจอ': 'Lock screen', 'ปลดล็อกหน้าจอ': 'Unlock screen', 'ปลดล็อก': 'Unlock', 'ปลดล็อกหน้าจอแล้ว': 'Screen unlocked', 'ล็อกหน้าจอ (เครื่องนี้)': 'Screen lock (this device)', 'รหัสล็อกหน้าจอ': 'Screen lock code', 'รหัสล็อก': 'Lock code', 'ลืมรหัส?': 'Forgot the code?', 'ใส่รหัสผ่านของบัญชีที่ใช้อยู่ เพื่อปลดล็อกและลบรหัสล็อกของเครื่องนี้': 'Enter the password of the account you are signed in with to unlock and remove this device\'s lock code.', 'รหัสผ่านบัญชีของคุณ': 'Your account password', 'ปลดล็อกด้วยรหัสบัญชี': 'Unlock with account password', 'ใส่รหัสผิดหลายครั้ง กรุณารอสักครู่': 'Too many wrong codes. Please wait a moment.', 'รหัสไม่ถูกต้อง': 'Wrong code', 'ใช้เฉพาะเครื่องนี้ เมื่อล็อกแล้วดูภาพสดได้อย่างเดียว ถ้าจะเปิดหน้าอื่นต้องใส่รหัสนี้ ใช้กันคนที่เดินมากดเล่น ไม่ใช่การป้องกันขั้นสูง': 'This device only. While locked, only the live view can be seen; any other page asks for this code. It keeps passers-by from clicking around; it is not strong protection.', 'รหัสปัจจุบัน': 'Current code', 'รหัสปัจจุบันไม่ถูกต้อง': 'The current code is wrong', 'รหัสใหม่': 'New code', 'ยืนยันรหัสใหม่': 'Confirm new code', 'อย่างน้อย 4 ตัว': 'At least 4 characters', 'รหัสสั้นเกินไป (อย่างน้อย 4 ตัว)': 'Code too short (at least 4 characters)', 'รหัสสองช่องไม่ตรงกัน': 'The two codes do not match', 'บันทึกรหัสล็อกแล้ว': 'Lock code saved', 'ลบรหัสล็อกแล้ว': 'Lock code removed', 'ลบรหัส': 'Remove code', 'ตั้งรหัสล็อกแล้ว': 'A lock code is set', 'ยังไม่ได้ตั้งรหัสล็อก': 'No lock code set', 'ล็อกตอนนี้': 'Lock now', 'เปลี่ยนหรือลบรหัส': 'Change or remove code', 'ตั้งรหัส': 'Set code', 'เมนูหลัก': 'Main menu', 'ดูได้เฉพาะสถานะ ไม่มีภาพจากกล้องและการตั้งค่าของลูกค้า': 'Status only: no camera video or settings of the customer', 'ออฟไลน์ — ศูนย์กลางติดต่อเซิร์ฟเวอร์ของพื้นที่นี้ไม่ได้ จึงไม่ทราบสถานะกล้อง': 'Offline: the central server cannot reach this site, so camera status is unknown', 'มีปัญหา': 'Problem', 'ไม่ทราบสถานะ': 'Unknown status',
    'เชื่อมต่อแบบเข้ารหัส (HTTPS)': 'Secure connection (HTTPS)',
    'ยังไม่เข้ารหัส (HTTP) — ปุ่มพูดต้องใช้ HTTPS': 'Not encrypted (HTTP) — Talk needs HTTPS',
    'เมนูพื้นที่และกล้อง': 'Sites and cameras menu', 'โหมดสี': 'Colour mode', '(กดเพื่อเปลี่ยน)': '(click to change)', 'เปลี่ยนโหมดสี': 'Change colour mode',
    'บัญชีของฉัน': 'My account', 'พื้นที่และกล้อง': 'Sites and cameras', 'ค้นหากล้อง…': 'Search cameras…', 'ทั่วไป': 'General',
    'พื้นที่นี้': 'This site', 'ยังไม่มีกล้อง': 'No cameras yet', 'เชื่อมต่อไม่ได้': 'Cannot connect', 'ทุกพื้นที่': 'All sites',
    'บัญชีนี้ยังไม่ได้รับสิทธิ์ดูพื้นที่ใด ติดต่อผู้ดูแลระบบ': 'This account has no access to any site. Contact your administrator.',
    'บัญชีนี้ยังไม่ได้รับสิทธิ์ดูพื้นที่ใด': 'This account has no access to any site',
    'เลือกพื้นที่ที่ต้องการดู': 'Choose a site to view',
    'ยังไม่มีกล้องในพื้นที่นี้': 'No cameras in this site', 'ไม่พบกล้องที่ค้นหา': 'No cameras match your search',
    'ผ่านศูนย์กลาง': 'via hub', 'ผู้ดูแลระบบ': 'Administrator', 'ตัว · ออนไลน์': 'online',
    // ---- login
    'ดูกล้องวงจรปิดทุกยี่ห้อจากที่เดียว ทั้งในเครือข่ายภายในและออนไลน์': 'Watch CCTV cameras of every brand in one place — on your local network or online',
    'ดูสด ย้อนหลัง และบันทึกอัตโนมัติ': 'Live view, playback and automatic recording',
    'AI ตรวจจับคน รถ สัตว์': 'AI detection of people, vehicles and animals',
    'หลายพื้นที่ หลายเซิร์ฟเวอร์ กำหนดสิทธิ์ได้': 'Multiple sites and servers with user permissions',
    'เข้าสู่ระบบ': 'Sign in', 'ใช้บัญชีที่ผู้ดูแลระบบสร้างให้': 'Use the account your administrator created',
    'ชื่อผู้ใช้': 'Username', 'รหัสผ่าน': 'Password', 'ออกจากระบบ': 'Sign out', 'ออกจากระบบ?': 'Sign out?',
    'เข้าสู่ระบบไม่สำเร็จ': 'Sign-in failed', 'กรุณาเข้าสู่ระบบ': 'Please sign in', 'ภาพย่อย': 'sub stream', 'กดปุ่ม': 'Press',
    // ---- live view
    'จำนวนช่องต่อหน้า': 'Tiles per page', 'คุณภาพภาพ': 'Image quality', 'หน้าถัดไป': 'Next page', 'กลับ': 'Back', 'ความละเอียดกล้อง': 'Camera resolution', 'ล้านพิกเซล': 'megapixels',
    'ฟังเสียงจากกล้อง': 'Listen to the camera', 'ฟังเสียง': 'Listen', 'ตรวจจับวัตถุแบบเรียลไทม์': 'Real-time object detection', 'AI สด': 'Live AI',
    'เต็มจอ': 'Full screen', 'พูด': 'Talk',
    'เต็มจอ (F)': 'Full screen (F)', 'ถ่ายภาพ': 'Snapshot', 'ถ่ายภาพ (S)': 'Snapshot (S)', 'ไม่ดับหน้าจอ': 'Keep screen on',
    'กล้องก่อนหน้า': 'Previous camera', 'กล้องก่อนหน้า (←)': 'Previous camera (←)', 'กล้องถัดไป': 'Next camera', 'กล้องถัดไป (→)': 'Next camera (→)',
    'ยังไม่มีภาพให้บันทึก': 'No picture to save yet', 'บันทึกภาพไม่ได้': 'Could not save the picture', 'บันทึกภาพแล้ว': 'Picture saved',
    'การพูดต้องเปิดเว็บผ่าน https:// เบราว์เซอร์จึงจะยอมให้ใช้ไมค์': 'Talk needs the page to be opened over https:// so the browser allows the microphone',
    'กำลังเปิดไมค์…': 'Opening microphone…',
    'ใช้ไมค์ไม่ได้ — กดอนุญาตไมโครโฟนในเบราว์เซอร์ และเช็กว่าเครื่องมีไมค์': 'Cannot use the microphone — allow it in the browser and check that this device has one',
    'หยุดพูด': 'Stop talking', 'ไมค์เปิดอยู่ — พูดได้เลย': 'Microphone is on — you can talk',
    'ต่อลำโพงกล้องไม่ได้ — กล้องรุ่นนี้อาจไม่รองรับเสียง 2 ทาง': 'Cannot reach the camera speaker — this camera may not support two-way audio',
    'AI กำลังเริ่ม…': 'AI is starting…', 'ไม่พบวัตถุ': 'No objects found',
    'รหัสผ่านกล้องไม่ถูกต้อง': 'Wrong camera password',
    'ไม่พบช่องภาพ — เช็กยี่ห้อหรือจำนวนช่อง': 'No video channel found — check the brand or number of channels',
    'กล้องออฟไลน์': 'Camera offline', 'เชื่อมต่อกล้องไม่ได้': 'Cannot connect to the camera', 'ดิสก์เต็ม บันทึกไม่ได้': 'Disk full, cannot record', 'บันทึกไม่สำเร็จ': 'Recording failed',
    'ยังไม่มีภาพ — ถ้ากล้องตั้งเป็น H.265 ให้กด SD หรือตั้งกล้องเป็น H.264': 'No picture yet — if the camera uses H.265 press SD or set the camera to H.264',
    'กล้องส่งภาพแบบ H.265 ซึ่งเบราว์เซอร์นี้เล่นไม่ได้ — ตั้งกล้องเป็น H.264 หรือดูผ่าน Safari / iPhone': 'The camera sends H.265, which this browser cannot play — set the camera to H.264 or use Safari / iPhone',
    'แก้ไขได้ที่แท็บอุปกรณ์': 'You can fix this in the Devices tab', 'เชื่อมต่อระบบสตรีมไม่ได้': 'Cannot reach the streaming engine',
    // ---- playback
    'วันก่อน': 'Previous day', 'วันถัดไป': 'Next day', '−30 วิ': '−30 s', '+30 วิ': '+30 s', 'เล่น': 'Play', 'หยุดชั่วคราว': 'Pause',
    'ตัดคลิป / ดาวน์โหลด': 'Clip / Download', 'เล่นไฟล์นี้ไม่ได้': 'Cannot play this file', 'กำลังโหลด…': 'Loading…',
    'มีภาพบันทึกรวม': 'Total recorded:', 'ชั่วโมงในวันนี้ — กดบนแถบเวลาเพื่อเลือกช่วงที่ต้องการดู': 'hours today — click the timeline to pick a time',
    'ไม่มีภาพบันทึกในวันนี้': 'No recordings today',
    'ภาพบันทึกของกล้องนี้เป็น H.265 ซึ่งเบราว์เซอร์นี้เล่นไม่ได้ — ตั้งกล้องเป็น H.264 หรือดาวน์โหลดคลิปไปเปิดด้วย VLC': 'Recordings from this camera are H.265, which this browser cannot play — set the camera to H.264 or download the clip and open it in VLC',
    'ไม่มีภาพบันทึกหลังเวลานี้': 'No recordings after this time', 'เริ่มเวลา': 'Start time', 'ความยาว': 'Length', 'ดาวน์โหลด': 'Download',
    'ได้ไฟล์ MP4 คุณภาพเดียวกับที่บันทึก (ไม่แปลงไฟล์) เปิดได้ด้วย VLC หรือโปรแกรมทั่วไป': 'You get an MP4 in the same quality as recorded (no re-encoding) that opens in VLC and common players',
    'กำลังเตรียมไฟล์ ดาวน์โหลดจะเริ่มเอง': 'Preparing the file — the download will start automatically',
    'ดาวน์โหลดคลิป': 'Download clip', 'นาที': 'min', 'ชั่วโมง': 'h',
    // ---- events / AI
    'คน': 'Person', 'รถยนต์': 'Car', 'มอเตอร์ไซค์': 'Motorcycle', 'รถกระบะ/บรรทุก': 'Truck', 'รถบัส': 'Bus', 'จักรยาน': 'Bicycle',
    'หมา': 'Dog', 'แมว': 'Cat', 'นก': 'Bird', 'วัว': 'Cow', 'ม้า': 'Horse', 'แกะ': 'Sheep', 'ช้าง': 'Elephant', 'ทั้งหมด': 'All', 'สัตว์': 'Animals',
    'ปิดการทำงาน': 'Turn off', 'เปิดแล้ว': 'Turned on', 'ปิดแล้ว': 'Turned off',
    'ไฟไหม้': 'Fire', 'ควัน': 'Smoke', 'รถชน': 'Crash', 'เหตุฉุกเฉิน': 'Emergencies',
    'AI จับไฟไหม้และรถชน': 'AI fire and crash watch', 'เตือนเมื่อเห็นไฟ ควัน หรือรถชนในภาพ': 'Alerts when a fire, smoke or a crash is seen',
    'เตือนเมื่อเห็น': 'Alert for', 'ใช้ได้เฉพาะ Windows 64 บิต': 'Only available on 64-bit Windows', 'ปิดอยู่': 'Off', 'เปิดใช้': 'Turn on',
    'กำลังเปิด AI อาจใช้เวลาสักครู่': 'Starting the AI, this can take a moment', 'ทำงานอยู่': 'Running',
    'ทำงานอยู่ แต่ยังไม่มีกล้องที่เปิด AI': 'Running, but no camera has AI turned on',
    'เลือกเหตุที่ต้องการให้แจ้งอย่างน้อย 1 อย่าง': 'Choose at least one thing to alert for',
    'เปิดครั้งแรกจะดาวน์โหลดประมาณ 2 GB จาก GitHub และ Hugging Face และใช้แรมประมาณ 3 GB ขณะทำงาน': 'The first time, about 2 GB is downloaded from GitHub and Hugging Face. It uses about 3 GB of memory while running.',
    'ยกเลิก': 'Cancel',
    'เปลี่ยน IP กล้อง': 'Change camera IP',
    'ซึ่งอยู่คนละวงกับเซิร์ฟเวอร์ ระบบจะเปลี่ยน IP ให้เป็นวงเดียวกัน': ', which is on another network than the server. Its IP will be changed to the same network',
    'IP ใหม่ของกล้อง': 'New camera IP',
    'เลือก IP ที่ยังไม่มีเครื่องอื่นใช้ รหัสผ่านผิดหลายครั้งกล้องอาจล็อก ถ้ากล้องยังไม่ได้ตั้งรหัสผ่านครั้งแรก ให้ตั้งก่อนด้วยหน้าเว็บของกล้อง': 'Choose an IP that no other device uses. Too many wrong passwords can lock the camera. If the camera has no password yet, set one first on its own web page',
    'กำลังส่งคำสั่งไปที่กล้อง… (ประมาณ 10 วินาที)': 'Sending the command to the camera… (about 10 seconds)',
    'ส่งข้อความเข้า Telegram หรือ LINE เมื่อ AI พบสิ่งใหม่ หรือกล้องมีปัญหา': 'Telegram or LINE messages when AI finds something new or a camera has a problem',
    'เมื่อ AI พบสิ่งใหม่หรือกล้องมีปัญหา ระบบส่งข้อความไปที่ Telegram (พร้อมภาพ) หรือ LINE (ข้อความอย่างเดียว) ตั้งอย่างน้อยหนึ่งช่องทาง': 'When AI finds something new or a camera has a problem, a message is sent to Telegram (with a picture) or LINE (text only). Set up at least one',
    'แจ้งเมื่อกล้องหลุด ไม่ได้บันทึกภาพ หรือเครื่องนี้หยุดทำงาน': 'Tell me when a camera goes offline, recording stops, or this computer was not running',
    'กล้องมีปัญหา': 'Camera problem',
    'ไม่ได้บันทึกภาพ': 'Not recording',
    'พื้นที่ออฟไลน์': 'Site offline',
    'กลับมาใช้งานได้': 'Working again',
    'เครื่องหยุดทำงาน': 'Computer was not running',
    'ดาวน์โหลดไม่สำเร็จ เครือข่ายส่งไฟล์อื่นมาแทน ระบบจะลองใหม่เอง': 'Download failed: the network sent a different file. It will try again by itself',
    'ติดตั้งไม่สำเร็จ: รุ่นใหม่ตอบเลขรุ่นไม่ตรง จึงยังใช้รุ่นเดิมต่อ': 'Installation failed: the new version reported a wrong version number, so the current one stays in use',
    'ระบบบันทึกในหน้าเหตุการณ์ และส่งเข้า Telegram หรือ LINE ถ้าตั้งค่าไว้ใน “แจ้งเตือน”': 'Saved on the Events page, and sent to Telegram or LINE if set up in “Alerts”.',
    'AI พลาดได้ ใช้เป็นตัวช่วยเตือนเท่านั้น ห้ามใช้แทนเครื่องตรวจจับควันหรือระบบแจ้งเหตุเพลิงไหม้': 'The AI can be wrong. Use it as an extra warning only, never instead of smoke detectors or a fire alarm system.',
    'เร็ว': 'Fast', 'สมดุล': 'Balanced', 'แม่นยำ': 'Accurate',
    'เบาที่สุด เหมาะเครื่องแรงน้อยหรือกล้องหลายตัว แม่นน้อยกว่า': 'Lightest. For slower machines or many cameras; less accurate.',
    'ค่าเริ่มต้น เร็วและแม่นพอดี': 'Default. A good balance of speed and accuracy.',
    'YOLOX-s (ภาพ 640)': 'YOLOX-s (640 px)',
    'จับวัตถุเล็กและไกลได้ดีที่สุด ใช้ CPU มากกว่า ~3 เท่า': 'Best for small and distant objects. Uses about 3× more CPU.',
    'แม่นยำที่สุด': 'Most accurate', 'แม่นกว่าระดับแม่นยำอีกขั้น ใช้ CPU มากกว่าระดับแม่นยำราว 2–3 เท่า เหมาะเครื่องแรงหรือกล้องไม่กี่ตัว': 'One step more accurate than Accurate. Uses about 2–3× more CPU than Accurate. For powerful machines or few cameras.',
    'โมเดล AI': 'AI model', 'เฉลี่ย': 'avg', 'มิลลิวินาที/ภาพ': 'ms per frame',
    'เปลี่ยนแล้วระบบเริ่ม AI ใหม่ทันที ค่าความเร็วที่เห็นเป็นของเครื่องนี้จริง': 'AI restarts as soon as you change it. The speed shown is measured on this machine.',
    'เปลี่ยนโมเดล AI แล้ว': 'AI model changed',
    'ยังไม่ได้ติดตั้ง AI ที่จับคน รถ และสัตว์ — เปิดตัวติดตั้ง GuruView อีกครั้งแล้วเลือกติดตั้ง AI': 'The AI that finds people, vehicles and animals is not installed. Run the GuruView installer again and choose to install AI',
    'ยังไม่ได้ติดตั้ง FFmpeg': 'FFmpeg is not installed', 'AI ทำงานไม่ได้': 'AI cannot run', 'ทุกกล้อง': 'All cameras', 'รีเฟรช': 'Refresh',
    'ไม่พบเหตุการณ์ตามที่เลือก': 'No events match your selection',
    'ยังไม่ได้ติดตั้ง — รันตัวติดตั้งอีกครั้ง': 'Not installed — run the installer again',
    // ---- storage
    'กำลังบันทึก': 'Recording', 'กำลังเริ่ม': 'Starting', 'รอ': 'Waiting', 'มีปัญหา': 'Problem', 'ไม่ได้บันทึก': 'Not recording',
    'ฮาร์ดดิสก์และการบันทึก': 'Storage and recording', 'ฮาร์ดดิสก์บันทึก': 'Recording disk', 'ความจุ': 'Capacity', 'ใช้ไป': 'Used', 'วิดีโอ': 'video',
    'ว่าง': 'Free', 'ใช้ต่อวัน (ประมาณ)': 'Per day (estimate)', 'พื้นที่พอเก็บได้': 'Space for', 'ประมาณ': 'about', 'วัน': 'days',
    'น้อยกว่าที่ตั้งไว้': 'less than the setting', 'ภาพเก่าจะถูกเขียนทับก่อนครบ': 'old footage will be overwritten before then',
    'การเก็บภาพ': 'Retention', 'เก็บย้อนหลัง (วัน)': 'Keep recordings for (days)', 'เว้นพื้นที่ว่างอย่างน้อย (GB)': 'Keep at least this much free (GB)',
    'ภาพที่เก่ากว่าจำนวนวันจะถูกลบ และถ้าดิสก์ใกล้เต็ม ภาพเก่าที่สุดจะถูกเขียนทับก่อน (เหมือน NVR)': 'Footage older than this is deleted, and when the disk is nearly full the oldest footage is overwritten first (like an NVR)',
    'บันทึก': 'Save', 'สถานะการบันทึกรายกล้อง': 'Recording status per camera', 'บันทึกแล้ว': 'Saved', 'ปิด': 'Close',
    'ความจุ, เก็บได้กี่วัน, สถานะการบันทึกของแต่ละกล้อง': 'Capacity, days of footage that fit, recording status of each camera',
    // ---- devices
    'สแกนหากล้อง': 'Scan for cameras', 'ช่อง': 'ch', '— กดเพื่อแก้ไข': '— click to edit', 'ยังไม่มีอุปกรณ์': 'No devices yet',
    'สแกนหากล้องในเครือข่าย': 'Scan the network for cameras', 'หรือกดปุ่ม + เพื่อใส่ข้อมูลกล้องเอง': 'or press + to enter a camera manually',
    'เพิ่มอุปกรณ์เอง': 'Add a device manually', 'เชื่อมต่อ': 'Connection', 'ไม่ได้ — เช็ก IP, พอร์ต และว่ากล้องเปิดอยู่': 'failed — check the IP, port and that the camera is on',
    'ตรวจพบรูปแบบสตรีม': 'stream format detected', 'ภาพหลัก': 'main stream',
    '(เบราว์เซอร์นี้จะใช้ภาพ SD แทนอัตโนมัติ)': '(this browser will use the SD stream automatically)',
    '— เบราว์เซอร์นี้เล่น H.265 ไม่ได้ แนะนำตั้งกล้องเป็น H.264': '— this browser cannot play H.265; set the camera to H.264',
    'เชื่อมต่อและเข้าสู่ระบบกล้องได้ ✓': 'Connected and signed in to the camera ✓',
    'ชื่อผู้ใช้หรือรหัสผ่านกล้องไม่ถูกต้อง (ถ้าใส่ผิดหลายครั้ง กล้องบางรุ่นจะล็อกชั่วคราว)': 'Wrong camera username or password (some cameras lock temporarily after several wrong attempts)',
    'เข้าสู่ระบบได้ แต่หาช่องภาพไม่เจอ (ลองครบทุกรูปแบบที่รู้จักแล้ว) — เลือกยี่ห้อ ONVIF หรือใส่ URL เอง': 'Signed in, but no video channel was found (every known format was tried) — choose the ONVIF brand or enter the URL yourself',
    'ได้ ✓': 'OK ✓', 'เชื่อมต่อได้ แต่กล้องตอบกลับผิดปกติ — ลองเปลี่ยนยี่ห้อเป็น ONVIF': 'Connected, but the camera replied unexpectedly — try the ONVIF brand',
    'พบผ่าน': 'found via', 'เปลี่ยน IP กล้องให้อยู่วงเดียวกับเซิร์ฟเวอร์ก่อน ด้วยโปรแกรม': 'change the camera IP to the server network first using',
    '(ฟรี) แล้วสแกนใหม่': '(free), then scan again', 'เพิ่ม': 'Add', 'ตั้งรหัสผ่าน': 'Set password',
    'ยังไม่ได้ตั้งรหัสผ่าน (ค่าโรงงาน) จึงยังดูภาพไม่ได้': 'has no password yet (factory default), so it cannot be viewed',
    'เปิดหน้าตั้งรหัสของกล้อง': 'Open the camera password page', 'ด้านล่าง หน้าจอ': 'below. The camera’s',
    'ของกล้องจะเปิดขึ้น': 'screen will open',
    'ตั้งรหัสผ่านที่แข็งแรง (อย่างน้อย 8 ตัว มีทั้งตัวอักษรและตัวเลข) แล้วกดยืนยัน': 'Set a strong password (at least 8 characters, letters and numbers) and confirm',
    'กลับมาที่หน้านี้ แล้วกด': 'Come back to this page and press', 'ตั้งรหัสแล้ว — เพิ่มกล้อง': 'Password set — add camera',
    'จากนั้นใส่รหัสเดียวกัน': 'then enter the same password',
    'ต้องเปิดจากคอมหรือมือถือที่อยู่ในเครือข่ายเดียวกับกล้อง': 'Open this from a computer or phone on the same network as the camera',
    'ตั้งรหัสผ่านกล้องครั้งแรก': 'Set the camera password for the first time',
    'ใส่ชื่อผู้ใช้และรหัสผ่านกล้องครั้งเดียว ระบบจะลองกับทุกตัว (ตัวละ 1 ครั้ง กล้องไม่ล็อก) ตัวที่รหัสตรงจะถูกเพิ่มพร้อมอ่านรุ่น ชื่อ และซีเรียลให้อัตโนมัติ': 'Enter the camera username and password once. It is tried on every camera (once each, so cameras do not lock). Cameras where it matches are added, and the model, name and serial are read automatically.',
    'ชื่อผู้ใช้กล้อง': 'Camera username', 'รหัสผ่านกล้อง': 'Camera password', 'โซน / จุดติดตั้ง': 'Zone / location', 'เช่น สำนักงาน': 'e.g. Office',
    'บันทึกตลอดเวลา': 'Record 24/7', 'เปิดบันทึกตลอดเวลาแล้ว': '24/7 recording is on', 'หยุดบันทึกแล้ว': 'Recording stopped',
    'หยุดบันทึกกล้องนี้ไหม? จะไม่มีภาพย้อนหลังของช่วงที่หยุด': 'Stop recording this camera? There will be no playback for the time it is stopped.',
    'บันทึกวิดีโอ 24 ชม. (HD)': 'Record video 24/7 (HD)', 'ตรวจจับคน / รถ / สัตว์ (AI)': 'Detect people / vehicles / animals (AI)',
    'เพิ่มกล้องที่เลือก': 'Add selected cameras', 'กรุณาใส่รหัสผ่านกล้อง': 'Please enter the camera password', 'กำลังเชื่อมต่อ…': 'Connecting…',
    'เพิ่มแล้ว': 'added', 'เพิ่มสำเร็จ': 'Added', 'ไม่สำเร็จ': 'failed',
    '(รหัสอาจต่างกัน ให้เปลี่ยนรหัสแล้วกดอีกครั้ง หรือเพิ่มทีละตัว)': '(the password may differ — change it and press again, or add them one by one)',
    'ลองตัวที่เหลืออีกครั้ง': 'Retry the remaining cameras', 'เสร็จ': 'Done',
    'กำลังค้นหากล้องในเครือข่ายเดียวกับเซิร์ฟเวอร์…': 'Looking for cameras on the same network as the server…',
    'ไม่พบกล้องในวง': 'No cameras found in', '— เช็กว่ากล้องเสียบสายและอยู่วงเดียวกับเซิร์ฟเวอร์': '— check the camera is plugged in and on the same network as the server',
    'พบกล้องใหม่': 'New cameras found:', 'ตัวในเครือข่าย': 'on the network',
    'กำลังสแกนเครือข่าย… (ประมาณ 10 วินาที)': 'Scanning the network… (about 10 seconds)',
    'ไม่เจอ? สแกนช่วง IP อื่น': 'Not found? Scan another IP range', 'เช่น 192.168.1.0/24': 'e.g. 192.168.1.0/24', 'สแกน': 'Scan',
    'ใส่ข้อมูลกล้องเอง': 'Enter camera details manually', 'กำลังสแกน': 'Scanning', 'เครือข่าย': 'network', '(ประมาณ 10 วินาที)': '(about 10 seconds)',
    'พบ': 'Found', 'อุปกรณ์ในวง': 'devices in', 'แล้วใส่รหัสผ่านกล้อง': 'and enter the camera password',
    '— เช็กว่ากล้องเสียบสายและอยู่วงเดียวกับเซิร์ฟเวอร์ หรือสแกนช่วง IP อื่นด้านล่าง': '— check the camera is plugged in and on the same network as the server, or scan another IP range below',
    'เพิ่มทั้งหมด': 'Add all', 'เพิ่มกล้องทั้งหมด': 'Add all cameras', 'เฟรม': 'frames',
    'ภาพสดจะเริ่มช้าได้ถึง': 'Live view may take up to', 'วินาที': 'seconds',
    'แนะนำตั้ง I-Frame Interval ในกล้องให้เท่ากับค่า fps (ภาพเริ่มภายใน ~1 วินาที)': 'set the camera’s I-Frame Interval equal to the fps value (picture starts within ~1 second)',
    'GB/วัน (ภาพหลัก, บันทึก 24 ชม.)': 'GB/day (main stream, 24/7 recording)',
    'ผู้ผลิต': 'Manufacturer', 'รุ่น': 'Model', 'ซีเรียล (S/N)': 'Serial (S/N)', 'เฟิร์มแวร์': 'Firmware', 'ชื่อในตัวกล้อง': 'Name on camera',
    'ประเภท': 'Type', 'ฮาร์ดแวร์': 'Hardware', 'ภาพหลัก (HD)': 'Main stream (HD)', 'ภาพย่อย (SD)': 'Sub stream (SD)',
    'พื้นที่บันทึกโดยประมาณ': 'Estimated storage', 'ความเร็วเปิดภาพ': 'Start-up speed', 'IP : พอร์ต': 'IP : port', 'รูปแบบสตรีม': 'Stream format',
    'อ่านจากกล้องเมื่อ': 'Read from camera at', 'ยังไม่มีข้อมูลจากกล้อง': 'No data from the camera yet', 'ข้อมูลกล้อง': 'Camera information',
    'เครือข่าย (IP)': 'Network (IP)', 'IP ใหม่': 'New IP', 'Gateway (เราเตอร์)': 'Gateway (router)', 'ขนาดวง (prefix, 24 = 255.255.255.0)': 'Subnet size (prefix, 24 = 255.255.255.0)', 'เปลี่ยน IP': 'Change IP',
    'ใช้ IP ที่ยังไม่มีเครื่องอื่นใช้ และอยู่วงเดียวกับเซิร์ฟเวอร์ กล้องจะย้ายไป IP ใหม่และภาพหายราว 1 นาที': 'Use an IP no other device uses, in the same network as the server. The camera moves to the new IP and the picture is gone for about a minute.',
    'ย้ายกล้องไปใช้ IP ใหม่ตอนนี้ไหม? ภาพจะหายราว 1 นาที ระบบจะเปลี่ยนที่อยู่ของกล้องในรายการให้เอง': 'Move the camera to the new IP now? The picture will be gone for about a minute; the camera\'s address in the list is updated automatically.',
    'กำลังเปลี่ยน IP… (สูงสุด 1 นาที)': 'Changing IP… (up to 1 minute)', 'เปลี่ยน IP แล้ว': 'IP changed', 'รหัสผ่านกล้อง': 'Camera password', 'รหัสผ่านใหม่': 'New password', 'เปลี่ยนรหัสผ่าน': 'Change password',
    'เปลี่ยนรหัสผ่านกล้องแล้ว (ระบบบันทึกรหัสใหม่ให้อัตโนมัติ)': 'Camera password changed (the new password is saved automatically)',
    'ระบบจะลองตั้งผ่าน Hikvision และ ONVIF ถ้ากล้องไม่ยอม ให้ใช้โปรแกรมของยี่ห้อหรือหน้าเว็บกล้องตามขั้นตอนด้านบน': 'The system tries Hikvision and ONVIF. If the camera refuses, use the brand\'s own tool or the camera\'s web page as described above.',
    'กล้องรุ่นนี้ไม่ยอมให้ตั้งรหัสแรกจากภายนอก — ใช้โปรแกรมตั้งรหัสของยี่ห้อ (Hikvision: SADP, Dahua: ConfigTool, UNV: EZTools) หรือหน้าเว็บของกล้อง แล้วค่อยเพิ่มกล้องที่นี่': 'This camera does not allow setting the first password remotely — use the brand\'s tool (Hikvision: SADP, Dahua: ConfigTool, UNV: EZTools) or the camera\'s web page, then add the camera here.',
    'IP หรือ Gateway ไม่ถูกต้อง': 'Invalid IP or gateway', 'ขนาดวง (prefix) ไม่ถูกต้อง': 'Invalid subnet size (prefix)', 'อ่านการตั้งค่าเครือข่ายของกล้องไม่ได้': 'Cannot read the camera\'s network settings',
    'กล้องใช้ IP นี้อยู่แล้ว': 'The camera already uses this IP', 'มีอุปกรณ์อื่นในระบบใช้ IP นี้แล้ว': 'Another device in the system already uses this IP', 'มีเครื่องอื่นในเครือข่ายใช้ IP นี้อยู่ — เลือก IP อื่น': 'Another machine on the network uses this IP — choose a different one',
    'หรือให้ระบบตั้งรหัสให้เลย': 'Or let the system set the password for you', 'รหัสผ่านใหม่ของกล้อง': 'New camera password', 'ยืนยันรหัสผ่าน': 'Confirm password',
    '8–16 ตัว มีตัวอักษรและตัวเลข': '8–16 characters, letters and digits', 'ตั้งรหัสผ่านให้กล้อง': 'Set the camera password', 'กำลังตั้งรหัสผ่านให้กล้อง…': 'Setting the camera password…', 'รหัสผ่านสองช่องไม่ตรงกัน': 'The two passwords do not match',
    'เซิร์ฟเวอร์เข้าถึง IP นี้ไม่ได้ (กล้องต้องอยู่วงเดียวกับเซิร์ฟเวอร์) — ใช้โปรแกรม SADP ของ Hikvision ตั้งรหัสแทน': 'The server cannot reach this IP (the camera must be on the server\'s network) — set the password with Hikvision\'s SADP tool instead',
    'รหัสผ่านต้องยาว 8–16 ตัว มีตัวอักษรและตัวเลข (ห้ามเว้นวรรค)': 'The password must be 8–16 characters with letters and digits (no spaces)',
    'ติดต่อกล้องที่ IP นี้ไม่ได้': 'Cannot reach a camera at this IP', 'กล้องนี้ตั้งรหัสผ่านไปแล้ว — ถ้าลืมรหัสต้องรีเซ็ตที่ตัวกล้อง': 'This camera already has a password — if it was forgotten, reset the camera itself',
    'กล้องไม่ยอมรับการตั้งรหัสผ่าน — รุ่นนี้อาจต้องตั้งด้วยโปรแกรม SADP ของ Hikvision': 'The camera refused the password — this model may need Hikvision\'s SADP tool',
    'ตั้งค่ากล้อง': 'Camera settings', 'กำลังอ่านค่าจากกล้อง…': 'Reading settings from the camera…', 'ภาพหลัก (HD)': 'Main stream (HD)', 'ภาพย่อย (SD)': 'Sub stream (SD)',
    'รูปแบบภาพ (Codec)': 'Video format (codec)', 'ความละเอียด': 'Resolution', 'เฟรมต่อวินาที (fps)': 'Frames per second (fps)', 'บิตเรต (kbps)': 'Bitrate (kbps)',
    'I-Frame ทุกกี่เฟรม (แนะนำเท่า fps)': 'I-frame every N frames (recommended = fps)', 'ใช้ค่านี้': 'Apply', 'ไม่พบข้อมูลภาพจากกล้อง': 'No video settings found on the camera',
    'ปรับภาพ': 'Image', 'ความสว่าง': 'Brightness', 'คอนทราสต์': 'Contrast', 'ความอิ่มสี': 'Saturation', 'ความคมชัด': 'Sharpness', 'โหมดกลางวัน/กลางคืน': 'Day / night mode',
    'กลางวัน (ภาพสี)': 'Day (colour)', 'กลางคืน (ขาวดำ/IR)': 'Night (black & white / IR)', 'อัตโนมัติ': 'Automatic', 'ปรับภาพไม่ได้:': 'Cannot adjust image:',
    'นาฬิกาในกล้อง': 'Camera clock', 'เวลาในกล้อง': 'Camera time', '· ต่างจากเซิร์ฟเวอร์': '· differs from the server by', 'วินาที': 'seconds', 'อ่านเวลาจากกล้องไม่ได้': 'Cannot read the camera clock',
    'ตั้งเวลากล้องให้ตรงกับเซิร์ฟเวอร์': 'Set camera clock to the server time', 'หมุน / ซูม (PTZ)': 'Pan / zoom (PTZ)', '▲ ขึ้น': '▲ Up', '▼ ลง': '▼ Down', '◀ ซ้าย': '◀ Left', '▶ ขวา': '▶ Right',
    '＋ ซูมเข้า': '＋ Zoom in', '－ ซูมออก': '－ Zoom out', 'กดค้างไว้เพื่อหมุน ปล่อยเพื่อหยุด': 'Hold to move, release to stop', 'เครื่องกล้อง': 'Camera unit', 'รีสตาร์ทกล้อง': 'Restart camera',
    'ตั้งค่าผ่าน ONVIF — ใช้ได้กับกล้องส่วนใหญ่ ส่วนระบบเฉพาะยี่ห้อ (เช่น ตรวจจับความเคลื่อนไหวในกล้อง, OSD) ยังตั้งที่หน้าเว็บของกล้อง': 'Set over ONVIF — works with most cameras. Brand-specific features (such as in-camera motion detection or OSD) are still set on the camera\'s own web page.',
    'ตั้งค่าภาพแล้ว (ภาพอาจสะดุดสักครู่)': 'Video settings applied (the picture may stutter briefly)', 'ปรับภาพแล้ว': 'Image adjusted', 'ตั้งเวลากล้องแล้ว': 'Camera clock set',
    'รีสตาร์ทกล้องตอนนี้ไหม? ภาพจะหายประมาณ 1–2 นาที และการบันทึกจะขาดช่วงนั้น': 'Restart the camera now? The picture will be gone for about 1–2 minutes and recording will pause meanwhile.', 'สั่งรีสตาร์ทกล้องแล้ว': 'Restart command sent',
    'กล้องไม่ยอมรับชื่อผู้ใช้/รหัสผ่านทาง ONVIF — เช็กว่าเปิด ONVIF ในกล้อง และรหัสผ่านถูกต้อง': 'The camera rejected the ONVIF login — check that ONVIF is enabled on the camera and the password is correct',
    'ติดต่อกล้องไม่ได้': 'Cannot reach the camera', 'กล้องไม่ตอบทางตำแหน่ง ONVIF (HTTP 404) — ส่วนใหญ่เพราะยังไม่ได้เปิด ONVIF ที่กล้อง เปิดหน้าเว็บของกล้อง แล้วเปิดใช้งาน ONVIF และสร้างผู้ใช้ ONVIF (Hikvision: Configuration > Network > Advanced Settings > Integration Protocol ชื่อเมนูต่างกันตามรุ่น) จากนั้นลองใหม่': 'The camera does not answer at its ONVIF address (HTTP 404). Most often ONVIF is switched off on the camera. Open the camera\'s own web page, enable ONVIF and create an ONVIF user (Hikvision: Configuration > Network > Advanced Settings > Integration Protocol; menu names differ by model), then try again.', 'ไม่พบสตรีมนี้ในกล้อง': 'Stream not found on the camera', 'รูปแบบภาพไม่รองรับ': 'Video format not supported',
    'กล้องรุ่นนี้ตั้งเป็น H.265 ผ่าน ONVIF ไม่ได้': 'This camera cannot be set to H.265 over ONVIF', 'ไม่พบแหล่งภาพของกล้อง': 'Camera video source not found',
    'กล้องไม่มีบริการปรับภาพผ่าน ONVIF': 'The camera has no image-settings service over ONVIF', 'กล้องรุ่นนี้ไม่มี PTZ (หมุน/ซูม)': 'This camera has no PTZ (pan/zoom)',
    'ไม่พบโปรไฟล์ของกล้อง': 'Camera profile not found', 'คำสั่ง PTZ ไม่ถูกต้อง': 'Invalid PTZ command', 'คำสั่งไม่ถูกต้อง': 'Invalid command', 'กล้องไม่มีบริการภาพผ่าน ONVIF': 'The camera has no video service over ONVIF',
    'ตั้งกล้องเป็น H.264': 'Set camera to H.264', 'กำลังตั้งค่า…': 'Applying…', 'ตั้งกล้องเป็น H.264 แล้ว': 'Camera set to H.264', 'กล้องเป็น H.264 อยู่แล้ว': 'Camera is already H.264',
    'ตั้งกล้องนี้เป็น H.264 ตอนนี้เลยไหม? ภาพจะสะดุดประมาณ 3–5 วินาที ความละเอียดและบิตเรตเดิมจะคงไว้ และภาพที่บันทึกต่อจากนี้จะเป็น H.264': 'Set this camera to H.264 now? The picture will stutter for about 3–5 seconds. Resolution and bitrate stay the same, and new recordings will be H.264.',
    'ตั้งค่าไม่ได้: ยังเข้าสู่ระบบกล้องไม่ได้ (รหัสผ่านผิดหรือกล้องออฟไลน์)': 'Cannot configure: not logged in to the camera yet (wrong password or camera offline)',
    'อ่านจากกล้องอีกครั้ง': 'Read from camera again', 'กำลังอ่าน…': 'Reading…', 'อ่านข้อมูลจากกล้องแล้ว': 'Camera information read',
    'ชื่อ': 'Name', 'เช่น หน้าประตู, NVR ชั้น 1': 'e.g. Front door, NVR floor 1', 'เช่น ถนนหน้าเทศบาล': 'e.g. Main street', 'ยี่ห้อ': 'Brand',
    'IP หรือชื่อโฮสต์': 'IP or host name', 'พอร์ต RTSP': 'RTSP port', 'จำนวนช่อง': 'Number of channels',
    'กล้องตัวเดียว = 1 · เครื่องบันทึก NVR/DVR = จำนวนช่องที่ใช้': 'Single camera = 1 · NVR/DVR = number of channels in use',
    'URL ภาพหลัก': 'Main stream URL', 'ใช้ {user} และ {pass} แทนชื่อผู้ใช้และรหัสผ่านด้านบน': 'Use {user} and {pass} in place of the username and password above',
    'URL ภาพย่อย (ไม่บังคับ)': 'Sub stream URL (optional)', 'เปิดใช้งาน': 'Enabled', 'บันทึกวิดีโอ 24 ชม.': 'Record video 24/7', 'คุณภาพที่บันทึก': 'Recording quality',
    'HD (ภาพหลัก)': 'HD (main stream)', 'SD (ประหยัดพื้นที่)': 'SD (saves space)', 'ทดสอบเชื่อมต่อ': 'Test connection',
    'กำลังทดสอบ (ระบบจะลองรูปแบบของทุกยี่ห้อให้อัตโนมัติ)…': 'Testing (every brand’s stream format is tried automatically)…',
    'กำลังตรวจสอบกล้อง…': 'Checking the camera…', 'ยังเชื่อมต่อกล้องไม่ได้ จะบันทึกไว้ก่อนไหม?': 'The camera cannot be reached yet. Save it anyway?',
    'ลบ': 'Delete', 'ลบแล้ว': 'Deleted', 'ปิดใช้งาน': 'disabled', 'กำหนด URL เอง': 'custom URL', 'ออกจากระบบ?': 'Sign out?',
    'เว้นว่าง = ใช้รหัสเดิม': 'Leave empty = keep the current password',
    // ---- sites
    'เซิร์ฟเวอร์นี้': 'This server', 'กล้องที่ต่อกับเซิร์ฟเวอร์นี้โดยตรง': 'Cameras connected directly to this server',
    'พื้นที่อื่น (เชื่อมผ่าน VPN)': 'Other sites (connected over VPN)',
    'ยังไม่มีพื้นที่อื่น กดปุ่ม + เพื่อเชื่อมเซิร์ฟเวอร์ของเทศบาลหรือหมู่บ้านเข้ามา': 'No other sites yet. Press + to connect another server.',
    'เพิ่มพื้นที่': 'Add site', 'ชื่อพื้นที่': 'Site name', 'เช่น เทศบาลตำบลบ้านใหม่': 'e.g. Branch office',
    'ที่อยู่เซิร์ฟเวอร์ (URL)': 'Server address (URL)', 'ปกติเป็น IP ใน VPN ของเซิร์ฟเวอร์พื้นที่นั้น': 'Usually that server’s IP inside the VPN',
    'กุญแจเชื่อมต่อ': 'Connection key', 'ดูได้ที่เซิร์ฟเวอร์พื้นที่นั้น: แท็บ': 'Find it on that server: tab', '→ กุญแจเชื่อมต่อ หรือคำสั่ง hub-token': '→ Connection key, or the hub-token command',
    'กำลังทดสอบ…': 'Testing…', 'เชื่อมต่อได้ ✓ พบกล้อง': 'Connected ✓ cameras found:', 'เลิกเชื่อมต่อ': 'Disconnect',
    '(ข้อมูลบนเซิร์ฟเวอร์พื้นที่นั้นไม่ถูกลบ)': '(data on that server is not deleted)',
    'ชื่อพื้นที่ของเซิร์ฟเวอร์นี้': 'Site name of this server', 'กุญแจเชื่อมต่อ (ให้เซิร์ฟเวอร์กลางใช้ดูกล้องของเครื่องนี้)': 'Connection key (lets the central server view this server’s cameras)',
    'ยังไม่ได้สร้าง': 'Not created yet',
    'เก็บเป็นความลับ ใครมีกุญแจนี้และเข้าถึงเครื่องนี้ได้ จะจัดการกล้องของเครื่องนี้ได้ทั้งหมด': 'Keep it secret. Anyone with this key who can reach this server can manage all its cameras.',
    'คัดลอก': 'Copy', 'บันทึกชื่อ': 'Save name', 'คัดลอกแล้ว': 'Copied', 'กด Ctrl+C เพื่อคัดลอก': 'Press Ctrl+C to copy',
    'สร้างกุญแจใหม่? เซิร์ฟเวอร์กลางที่ใช้กุญแจเดิมจะเชื่อมต่อไม่ได้จนกว่าจะใส่กุญแจใหม่': 'Create a new key? The central server using the old key cannot connect until you enter the new one.',
    'สร้างกุญแจแล้ว': 'Key created',
    // ---- users
    'ดูภาพ': 'Can view',
    'ล็อกอัตโนมัติเมื่อไม่ใช้งาน 30 วินาที (ต้องตั้งรหัสก่อน)': 'Lock automatically after 30 seconds without use (needs a code)',
    'ผู้ดูแลระบบ (ทุกพื้นที่)': 'Administrator (all sites)', 'ดูภาพอย่างเดียว': 'View only', 'ยังไม่ได้รับสิทธิ์พื้นที่ใด': 'No site access yet',
    'เพิ่มผู้ใช้': 'Add user', 'สิทธิ์': 'Role', 'ดูภาพได้ที่พื้นที่': 'Can view sites', 'ทุกพื้นที่ (รวมพื้นที่ที่เพิ่มในอนาคต)': 'All sites (including sites added later)',
    'อย่างน้อย 8 ตัว': 'At least 8 characters', 'เลือกพื้นที่ที่ให้ดูได้อย่างน้อย 1 แห่ง': 'Choose at least one site this user may view',
    'ลบผู้ใช้': 'Delete user', 'ตั้งรหัสผ่านใหม่ (เว้นว่าง = ไม่เปลี่ยน)': 'New password (leave empty = unchanged)',
    // ---- audit
    'ประวัติการใช้งาน': 'Activity log', 'ยังไม่มีประวัติ': 'No activity yet', 'ดูกล้อง': 'Viewed camera', 'พูดผ่านกล้อง': 'Talked through camera',
    'เพิ่มอุปกรณ์': 'Add device', 'แก้ไขอุปกรณ์': 'Edit device', 'ลบอุปกรณ์': 'Delete device', 'แก้ไขพื้นที่': 'Edited site', 'ลบพื้นที่': 'Deleted site',
    'แก้ไขผู้ใช้': 'Edited user', 'เปลี่ยนรหัสผ่าน': 'Change password', 'แก้ไขการตั้งค่า': 'Changed settings', 'สร้างกุญแจเชื่อมต่อใหม่': 'Created a new connection key',
    'จัดการอุปกรณ์ในพื้นที่อื่น': 'Managed devices on another site',
    'ใครเข้าระบบ ดูกล้องไหน ดูย้อนหลัง/ดาวน์โหลดอะไร และแก้ไขอะไร เมื่อไหร่': 'Who signed in, which cameras they viewed, what they played back or downloaded, and what they changed — and when',
    // ---- settings
    'การแสดงผล': 'Appearance', 'อัตโนมัติ': 'Automatic', 'กลางวัน': 'Light', 'กลางคืน': 'Dark', 'ความปลอดภัย': 'Security', 'ภาษา': 'Language',
    'รหัสผ่านเดิม': 'Current password', 'รหัสผ่านใหม่': 'New password', 'ระบบ': 'System', 'ชื่อระบบ (แสดงบนหน้าเว็บและแอป)': 'System name (shown on the web page and app)',
    'แจ้งเตือน': 'Alerts', 'เมื่อ AI พบสิ่งใหม่ ระบบส่งข้อความไปที่ Telegram (พร้อมภาพ) หรือ LINE (ข้อความอย่างเดียว) ตั้งอย่างน้อยหนึ่งช่องทาง': 'When the AI finds something new, a message is sent to Telegram (with the snapshot) or LINE (text only). Set at least one channel.',
    'LINE user หรือ group ID': 'LINE user or group ID',
    'ช่วงห่างต่อกล้อง (วินาที)': 'Gap per camera (seconds)', 'ตั้งไว้แล้ว (เว้นว่างเพื่อใช้ค่าเดิม)': 'Already set (leave empty to keep it)', 'ส่งข้อความทดสอบ': 'Send a test message',
    'กำลังส่ง…': 'Sending…', 'ส่งแล้ว': 'Sent', 'โทเค็นไม่ถูกต้อง': 'Invalid token', 'ยังไม่ได้ตั้งค่าช่องทางแจ้งเตือน': 'No alert channel is set up',
    'Chat ID ของ Telegram ต้องเป็นตัวเลข (หรือ @ชื่อช่อง)': 'The Telegram chat ID must be a number (or @channelname)',
    'LINE user/group ID ต้องขึ้นต้นด้วย U, C หรือ R ตามด้วยอักขระ 32 ตัว': 'The LINE user/group ID must start with U, C or R followed by 32 characters',
    'ช่วงห่างระหว่างการแจ้งเตือนต้องอยู่ระหว่าง 5 ถึง 3600 วินาที': 'The gap between alerts must be 5 to 3600 seconds',
    'ที่อยู่เซิร์ฟเวอร์อัปเดต': 'Update server address', 'ระบบสตรีม: กำลังตรวจสอบ…': 'Streaming engine: checking…', 'อัปเดตซอฟต์แวร์': 'Software update',
    'กำลังตรวจสอบ…': 'Checking…', 'เปลี่ยนรหัสผ่านแล้ว': 'Password changed', 'ระบบสตรีมทำงานปกติ': 'Streaming engine is running', 'การบันทึกและประวัติ': 'Recording and history', 'แจ้งเมื่อพบ': 'Alert when it finds', 'ทุก': 'every',
    'เพิ่มกล้อง': 'Add camera', 'แก้ไขกล้อง': 'Edit camera', 'เพิ่มกล้องเอง': 'Add a camera by hand', 'ยังไม่มีกล้อง': 'No cameras yet', 'แก้ไขได้ที่เมนูกล้อง': 'Fix it in the Camera menu',
    'IP ของกล้อง': 'Camera IP', 'พอร์ต': 'Port', 'รายละเอียดทั้งหมด': 'All details', 'ตั้งค่าเพิ่มเติม (ยี่ห้อ, พอร์ต, NVR)': 'More settings (brand, port, NVR)',
    'เว้นว่าง = ใช้ชื่อในกล้อง': 'Empty = use the name in the camera',
    'เครื่องนี้': 'This device', 'การใช้งาน': 'Everyday use', 'ภาษาและการแสดงผล': 'Language and appearance', 'ไทย / English, สว่าง / มืด': 'Thai / English, light / dark',
    'ให้ดูภาพได้อย่างเดียว จนกว่าจะใส่รหัส': 'Viewing only until the code is entered', 'รหัสผ่านที่ใช้เข้าโปรแกรมนี้': 'The password you sign in with',
    'เพิ่มคน และเลือกว่าใครดูหรือตั้งค่าได้': 'Add people and choose who can view or change settings', 'พื้นที่ที่เหลือ และเก็บภาพย้อนหลังกี่วัน': 'Free space and how many days to keep',
    'ส่งข้อความเข้า Telegram หรือ LINE': 'Send messages to Telegram or LINE', 'ดูกล้องจากข้างนอกผ่านเซิร์ฟเวอร์กลาง': 'Watch from outside through the central server',
    'เวอร์ชันที่ใช้อยู่ และการอัปเดตอัตโนมัติ': 'Current version and automatic updates', 'ดูวันหมดอายุ และใส่รหัสใหม่': 'See the end date and enter a new key',
    'ใครเข้าระบบ ดูกล้องไหน และแก้ไขอะไร': 'Who signed in, watched which camera and changed what', 'สำหรับผู้ให้บริการที่ดูแลหลายเครื่อง': 'For providers who look after several servers',
    'ตั้งค่าขั้นสูง': 'Advanced', 'ชื่อระบบ และที่อยู่เซิร์ฟเวอร์อัปเดต': 'System name and update server address', 'เลือกสิ่งที่ต้องการให้แจ้งอย่างน้อย 1 อย่าง': 'Choose at least one thing to be alerted about',
    'ระบบสตรีมไม่ตอบสนอง': 'Streaming engine is not responding', 'ยังไม่ได้ตรวจสอบ': 'Not checked yet', 'เป็นเวอร์ชันล่าสุดแล้ว': 'You are up to date',
    'มีเวอร์ชันใหม่': 'New version available:', 'กำลังดาวน์โหลดและตรวจสอบไฟล์…': 'Downloading and verifying the file…',
    'กำลังติดตั้ง ระบบจะรีสตาร์ตเองสักครู่…': 'Installing — the system will restart by itself in a moment…',
    'รหัสใช้งาน': 'Licence', 'รหัสใช้งานใกล้หมดอายุ ใช้ได้ถึงวันที่': 'Licence ends soon, valid until', 'ใช้ได้ถึงวันที่': 'Valid until', 'ถาวร': 'Permanent', 'รหัสใช้งานใหม่ (วางทั้งหมด)': 'New licence key (paste all of it)', 'ใช้รหัสนี้': 'Use this key', 'รหัสใช้งานหมดอายุ': 'The licence has expired', 'การบันทึกภาพยังทำงานต่อ ใส่รหัสใหม่เพื่อกลับมาดูภาพ': 'Recording continues. Enter a new key to view the cameras again.', 'ติดต่อผู้ดูแลระบบเพื่อต่ออายุ': 'Ask your administrator to renew it', 'รหัสติดตั้งไม่ถูกต้อง': 'That key is not valid', 'รหัสติดตั้งหมดอายุแล้ว': 'That key has already expired',
    'เวอร์ชันที่ใช้อยู่': 'Current version', 'ตรวจสอบอัปเดต': 'Check for updates', 'อัปเดตตอนนี้': 'Update now', 'ตรวจล่าสุด': 'Last checked', 'อัปเดตอัตโนมัติ (ตอนเปิดโปรแกรม และทุกคืนราวตี 3)': 'Update automatically (at start and every night around 3 a.m.)',
    'เครื่องนี้ไม่ได้ติดตั้งด้วยตัวติดตั้ง จึงอัปเดตเองไม่ได้ — ติดตั้งเวอร์ชันใหม่ทับด้วยตัวติดตั้งแทน': 'This machine was not set up with the installer, so it cannot update itself — install the new version over it with the installer instead',
    // ---- misc / common
    'เกิดข้อผิดพลาด': 'Error', 'เฉพาะผู้ดูแลระบบ': 'Administrators only', 'ไม่อนุญาต': 'Not allowed', 'ไม่พบ': 'Not found',
    // ---- more labels
    'ผู้ดู': 'Viewer', 'ออฟไลน์': 'Offline', 'เพิ่มกล้อง (ระบบค้นหาให้อัตโนมัติ)': 'Add cameras (found automatically)',
    'ติดต่อผู้ดูแลระบบเพื่อเพิ่มกล้อง': 'Contact your administrator to add cameras', 'ทุกโซน': 'All zones', 'หน้าก่อน': 'Previous page',
    'พูดผ่านลำโพงกล้อง (กล้อง 2 ทาง)': 'Talk through the camera speaker (two-way audio)', 'รอข้อมูลการบันทึก': 'Waiting for recording data',
    '· มีภาพตั้งแต่': '· footage since', 'URL กำหนดเอง': 'Custom URL', 'ไม่ทราบยี่ห้อ': 'Unknown brand', 'ยังไม่ Activate': 'Not activated',
    'คนละวง IP': 'different IP range', 'กล้องยังใช้ IP ค่าโรงงาน': 'The camera still uses its factory IP',
    'กล้องอยู่คนละวง IP กับเซิร์ฟเวอร์': 'The camera is on a different IP range than the server',
    'ConfigTool ของ Dahua': 'Dahua ConfigTool', 'SADP ของ Hikvision': 'Hikvision SADP', 'ของผู้ผลิต': 'the manufacturer\u2019s tool',
    'รอเพิ่ม': 'Waiting to add', 'ค้นหากล้อง': 'Find cameras', 'เว้นว่าง = ใช้กุญแจเดิม': 'Leave empty = keep the current key',
    'สร้างกุญแจใหม่': 'Create new key', 'สร้างกุญแจ': 'Create key', 'คุณ': 'You', 'ดูภาพ:': 'View:', 'ผ่าน': 'via', 'ใน': 'in', 'กำลังตรวจสอบ': 'Checking',
    '⚠ ยังไม่ได้ติดตั้ง FFmpeg (ใช้บันทึกวิดีโอ) — เปิดตัวติดตั้ง GuruView อีกครั้งแล้วเลือกติดตั้ง FFmpeg': '⚠ FFmpeg is not installed (needed for recording) — run the GuruView installer again and choose FFmpeg',
    '— กล้องรุ่นนี้ไม่เปิดเผยรุ่น/ซีเรียลผ่านเครือข่าย': '— this camera does not expose its model/serial over the network',
    // ---- server messages
    'ข้อมูลใหญ่เกินไป': 'Data too large', 'รูปแบบข้อมูลไม่ถูกต้อง': 'Invalid data format', 'กรุณาใส่ชื่อพื้นที่': 'Please enter a site name',
    'URL ไม่ถูกต้อง เช่น http://10.77.0.2:18080': 'Invalid URL, e.g. http://10.77.0.2:18080', 'URL ต้องขึ้นต้นด้วย http:// หรือ https://': 'The URL must start with http:// or https://',
    'กุญแจเชื่อมต่อไม่ถูกต้อง (ขึ้นต้นด้วย giv_)': 'Invalid connection key (it starts with giv_)', 'กุญแจเชื่อมต่อพื้นที่นี้ไม่ถูกต้อง': 'The connection key for this site is invalid',
    'ไม่ได้ (ออฟไลน์?)': 'failed (offline?)', 'ใส่รหัสผิดหลายครั้ง กรุณารอ 5 นาที': 'Too many wrong attempts. Please wait 5 minutes.',
    'ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง': 'Wrong username or password', 'ไม่มีสิทธิ์ดูพื้นที่นี้': 'You do not have access to this site',
    'ไม่พบกล้อง': 'Camera not found', 'ช่วงเวลาไม่ถูกต้อง': 'Invalid time range', 'ไฟล์ไม่ถูกต้อง': 'Invalid file', 'มีกล้อง': 'A camera',
    'อยู่ในระบบแล้ว': 'is already in the system', 'ไม่พบอุปกรณ์': 'Device not found', 'อ่านข้อมูลไม่ได้: รหัสผ่านกล้องไม่ถูกต้อง': 'Cannot read: wrong camera password',
    'อ่านข้อมูลไม่ได้: ยังเข้าสู่ระบบกล้องไม่ได้ (กล้องออฟไลน์?)': 'Cannot read: cannot sign in to the camera yet (camera offline?)', 'รหัสผ่านเดิมไม่ถูกต้อง': 'The current password is wrong',
    'ที่อยู่เซิร์ฟเวอร์อัปเดตต้องขึ้นต้นด้วย http:// หรือ https://': 'The update server address must start with http:// or https://',
    'กรุณาใส่ชื่อระบบ': 'Please enter a system name', 'กรุณาใส่ชื่อพื้นที่ของเซิร์ฟเวอร์นี้': 'Please enter a site name for this server',
    'กุญแจเชื่อมต่อไม่ถูกต้อง': 'Invalid connection key', 'ปลายทางตอบกลับ': 'The remote server replied',
    'เชื่อมต่อไม่ได้ — เช็ก URL, VPN และว่าเซิร์ฟเวอร์ปลายทางเปิดอยู่': 'Cannot connect — check the URL, the VPN and that the remote server is on',
    'ไม่พบพื้นที่': 'Site not found', 'มีชื่อผู้ใช้นี้แล้ว': 'This username already exists', 'ไม่พบผู้ใช้': 'User not found',
    'ต้องมีผู้ดูแลระบบอย่างน้อย 1 คน': 'There must be at least one administrator', 'ลบบัญชีของตัวเองไม่ได้': 'You cannot delete your own account', 'ไม่พบไฟล์': 'File not found',
    'ตัดคลิปได้ครั้งละไม่เกิน 2 ชั่วโมง': 'A clip can be at most 2 hours', 'ไม่มีภาพบันทึกในช่วงเวลานี้': 'No recordings in this time range',
    'จำนวนวันต้องเป็น 1–365': 'Days must be between 1 and 365', 'พื้นที่สำรองต้องเป็น 1–1000 GB': 'Reserved space must be between 1 and 1000 GB', '(ลบแล้ว)': '(deleted)',
    'ยังไม่ได้เปิด HTTPS ในวง LAN': 'LAN HTTPS is not enabled yet', 'เกิดข้อผิดพลาดในระบบ': 'A system error occurred',
    'ชื่อผู้ใช้ต้องเป็น a-z, 0-9, . _ - ยาว 3–32 ตัว': 'The username must use a-z, 0-9, . _ - and be 3–32 characters', 'รหัสผ่านต้องยาวอย่างน้อย': 'The password must be at least',
    'รหัสผ่านยาวเกินไป': 'The password is too long', 'ตรวจหาอัตโนมัติ (ทุกยี่ห้อ)': 'Auto-detect (all brands)', 'ONVIF (ยี่ห้ออื่นที่รองรับ ONVIF)': 'ONVIF (other brands that support ONVIF)',
    'พอร์ต ONVIF / HTTP': 'ONVIF / HTTP port', 'กำหนด URL เอง (RTSP)': 'Custom URL (RTSP)', 'กรุณาเลือกยี่ห้อ': 'Please choose a brand', 'กรุณาใส่ชื่ออุปกรณ์': 'Please enter a device name',
    'URL หลักต้องขึ้นต้นด้วย rtsp:// (หรือ rtsps://, http://, onvif://)': 'The main URL must start with rtsp:// (or rtsps://, http://, onvif://)', 'URL ย่อยไม่ถูกต้อง': 'Invalid sub stream URL',
    'IP หรือชื่อโฮสต์ไม่ถูกต้อง': 'Invalid IP or host name', 'พอร์ตต้องเป็นตัวเลข 1–65535': 'The port must be a number between 1 and 65535',
    'จำนวนช่องต้องเป็น 1–64': 'The number of channels must be between 1 and 64', 'รูปแบบ path ของสตรีมไม่ถูกต้อง': 'Invalid stream path',
    'Hikvision รุ่นเก่า / EZVIZ': 'Hikvision (older) / EZVIZ', 'Reolink (ใหม่)': 'Reolink (new)', 'ทั่วไป (XMeye / Jovision)': 'Generic (XMeye / Jovision)',
    'เขียนโฟลเดอร์บันทึก': 'Write to the recording folder', 'ไม่ได้': 'failed',
    'ยังไม่ได้ต่อฮาร์ดดิสก์สำหรับบันทึก (โฟลเดอร์บันทึกอยู่บนดิสก์ระบบ) — ระบบจะไม่บันทึกเพื่อป้องกันดิสก์ระบบเต็ม': 'No recording disk is attached (the recording folder is on the system disk) — recording is paused to keep the system disk from filling up',
    'ยังไม่ได้ติดตั้ง FFmpeg (เปิดตัวติดตั้งอีกครั้ง)': 'FFmpeg is not installed (run the installer again)', 'FFmpeg หยุดทำงาน': 'FFmpeg stopped',
    'ช่วง IP ไม่ถูกต้อง ใช้รูปแบบเช่น 192.168.1.0/24 (เฉพาะ IP ภายใน /22 – /30)': 'Invalid IP range. Use a form like 192.168.1.0/24 (private addresses only, /22 – /30)',
    'เซิร์ฟเวอร์นี้ยังไม่ได้ติดตั้งส่วน AI (เปิดตัวติดตั้งอีกครั้ง)': 'The AI component is not installed on this server (run the installer again)',
    'เปิด AI สดพร้อมกันได้': 'Live AI can run on at most', 'กล้อง ปิดกล้องอื่นก่อน': 'cameras at once — close another camera first',
    'ไม่รู้จักระดับนี้': 'Unknown level', 'ยังไม่ได้ติดตั้งโมเดลระดับนี้ — รันตัวติดตั้งอีกครั้งเพื่อดาวน์โหลด': 'This model level is not installed — run the installer again to download it',
    'เซิร์ฟเวอร์อัปเดตตอบกลับ': 'The update server replied', 'ยังไม่ได้ตั้งที่อยู่เซิร์ฟเวอร์อัปเดต': 'No update server address is set', 'ข้อมูลอัปเดตไม่ถูกต้อง': 'Invalid update information',
    'เช็กอัปเดตไม่สำเร็จ': 'Could not check for updates', 'เครื่องนี้ไม่ได้ติดตั้งด้วยตัวติดตั้ง จึงอัปเดตอัตโนมัติไม่ได้': 'This machine was not set up with the installer, so it cannot update automatically',
    'ไม่มีอัปเดตใหม่ให้ติดตั้ง': 'There is no new update to install', 'ไฟล์อัปเดตใหญ่ผิดปกติ': 'The update file is unusually large', 'ไฟล์อัปเดตเสียหาย (checksum ไม่ตรง)': 'The update file is damaged (checksum mismatch)',
    'ลายเซ็นไม่ถูกต้อง ไฟล์นี้ไม่ได้มาจากผู้พัฒนา': 'Invalid signature — this file does not come from the developer', 'อัปเดตไม่สำเร็จ': 'Update failed', 'ติดตั้งไม่สำเร็จ': 'Installation failed',
    // ---- hub pairing / overview
    'เชื่อมต่อ IP นี้ไม่ได้ — อาจไม่ใช่กล้อง หรือกล้องยังปิดอยู่ ถ้า IP ผิดจะบันทึกวิดีโอไม่ได้\n\nบันทึกไว้ก่อนแม้ยังเชื่อมต่อไม่ได้ไหม?': 'Cannot reach this IP. It may not be a camera, or the camera is still off. If the IP is wrong, nothing can be recorded.\n\nSave anyway?',
    'ชื่อผู้ใช้หรือรหัสผ่านกล้องไม่ถูกต้อง': 'Wrong camera username or password',
    'โซนตรวจจับ': 'Detection zone',
    'ระบุพื้นที่ที่ต้องการตรวจจับ': 'Outline the area to detect',
    'รอให้ภาพขึ้นก่อน': 'Wait for the picture first',
    'คลิกบนภาพเพื่อวางจุดมุมของพื้นที่ที่ต้องการตรวจจับ (อย่างน้อย 3 จุด)': 'Click the picture to place corner points of the area to detect (at least 3)',
    'ลบจุดล่าสุด': 'Undo last point',
    'ล้าง (ทั้งภาพ)': 'Clear (whole picture)',
    'ต้องมีอย่างน้อย 3 จุด': 'At least 3 points are needed',
    'บันทึกโซนแล้ว': 'Zone saved',
    'ตรวจจับทั้งภาพ': 'Detecting the whole picture',
    'โซนไม่ถูกต้อง ต้องมี 3 จุดขึ้นไป': 'Invalid zone, 3 points or more are needed',
    'รหัสเชื่อมต่อที่ยังไม่ได้ใช้': 'Unused pairing codes',
    'หมดอายุ': 'expires',
    'พื้นที่ของลูกค้า': 'Customer sites',
    'เชื่อมออนไลน์': 'Connected online',
    'ยังไม่มีพื้นที่ของลูกค้า กดปุ่ม + เพื่อสร้างรหัสเชื่อมต่อให้ลูกค้าไปกรอกบนเครื่องของเขา': 'No customer sites yet. Press + to create a pairing code for the customer to enter on their server.',
    'ชื่อพื้นที่ / ชื่อลูกค้า': 'Site / customer name',
    'เช่น ร้านกาแฟสาขา 1': 'e.g. Coffee shop, branch 1',
    'ระบบจะสร้างรหัสเชื่อมต่อ ให้ลูกค้ากรอกรหัสนี้ที่ ตั้งค่า > เชื่อมต่อบริการ บนเครื่อง GuruView ของเขา เสร็จแล้วพื้นที่จะโผล่ที่นี่เอง': 'A pairing code will be created. The customer enters it at Settings > Connect to service on their GuruView server, and the site then appears here.',
    'เชื่อมต่อด้วย URL (VPN)': 'Connect by URL (VPN)',
    'สร้างรหัสเชื่อมต่อ': 'Create pairing code',
    'รหัสเชื่อมต่อของ': 'Pairing code for',
    'ใช้ได้ 7 วัน ครั้งเดียว': 'Valid for 7 days, single use',
    'สร้างรหัสแล้ว': 'Code created',
    'พื้นที่นี้เชื่อมเข้ามาเองด้วยรหัสเชื่อมต่อ ไม่ต้องตั้งค่าเพิ่ม': 'This site connected itself with a pairing code. No further setup needed.',
    'ตัว': 'cam.',
    'เชื่อมต่อบริการ': 'Connect to service',
    'ภาพรวม': 'Overview',
    'ต้องดูแล': 'need attention',
    'ปกติทั้งหมด': 'all normal',
    'กล้อง': 'Camera',
    'เห็นล่าสุด': 'Last seen',
    'เชื่อมต่อแล้ว': 'Connected',
    'ยกเลิกการเชื่อมต่อ': 'Disconnect',
    'เชื่อมต่ออยู่ ผู้ให้บริการดูแลและคุณดูกล้องออนไลน์ได้': 'Connected. Your provider can support you and you can view cameras online.',
    'ยกเลิกการเชื่อมต่อกับเซิร์ฟเวอร์กลาง? จะดูกล้องออนไลน์ผ่านบริการไม่ได้จนกว่าจะเชื่อมใหม่': 'Disconnect from the central server? Online viewing through the service stops until you reconnect.',
    'ให้ผู้ให้บริการดูแลระบบและดูกล้องนี้ออนไลน์ได้ โดยไม่ต้องตั้งค่า router หรือ VPN กรอกที่อยู่และรหัสที่ผู้ให้บริการให้มา': 'Let your provider support this system and view its cameras online, with no router or VPN setup. Enter the address and code your provider gave you.',
    'ที่อยู่เซิร์ฟเวอร์กลาง': 'Central server address',
    'รหัสเชื่อมต่อ': 'Pairing code',
    'รหัสเชื่อมต่อไม่ถูกต้องหรือหมดอายุ': 'Pairing code is invalid or expired',
    'ที่อยู่เซิร์ฟเวอร์กลางไม่ถูกต้อง เช่น https://cctv.example.com': 'Invalid central server address, e.g. https://cctv.example.com',
    'ที่อยู่เซิร์ฟเวอร์กลางต้องขึ้นต้นด้วย http:// หรือ https://': 'Central server address must start with http:// or https://',
    'เชื่อมต่อเซิร์ฟเวอร์กลางไม่ได้ — เช็กที่อยู่และอินเทอร์เน็ต': 'Cannot reach the central server. Check the address and internet.',
  };

  // Sentences with numbers or other values inside. $1.. are filled in, then the result is translated again.
  const P = [
    [/^ตอนนี้ (\S+) · Gateway (\S+)( · ใช้ DHCP)?$/, (_, a, g, d) => `Now ${a} · Gateway ${g}${d ? ' · DHCP' : ''}`],
    [/^กล้อง (.*) ตอนนี้ใช้$/, 'Camera $1 now uses'], [/^เปลี่ยนเป็น (\S+) แล้ว ✓ กลับไปกด "เพิ่ม" ได้เลย$/, 'Changed to $1 ✓ Go back and press "Add"'],
    [/^รุ่น (\S+) เปิดไม่ขึ้น ระบบย้อนกลับมาใช้รุ่น (\S+) ให้แล้ว$/, 'Version $1 did not start, so version $2 was put back'],
    [/^AI ตอบไม่ได้หลายครั้งติดกัน ระบบจะเริ่มใหม่เอง (.*)$/, 'The AI failed several times in a row and will restart by itself $1'],
    [/^ติดตั้งไม่สำเร็จ: รุ่นใหม่เปิดไม่ขึ้นบนเครื่องนี้ จึงยังใช้รุ่นเดิมต่อ (.*)$/, 'Installation failed: the new version does not start on this computer, so the current one stays in use $1'],
    [/^เชื่อมต่อ (\S+) ไม่ได้ — IP นี้อาจไม่ใช่กล้อง หรือกล้องปิดอยู่ \(ยังไม่บันทึก\)$/, 'Cannot reach $1 — this IP may not be a camera, or the camera is off (not saved)'],
    [/^(\S+) ตอบกลับแต่ไม่ใช่กล้อง \(หาช่องภาพ RTSP ไม่เจอ\) จึงไม่บันทึก$/, '$1 answered but is not a camera (no RTSP stream found), not saved'],
    [/^(\d+) พื้นที่$/, '$1 sites'],
    [/^ต้องตรวจ (\d+)$/, 'Needs attention: $1'], [/^ต้องตรวจ: (.*)$/, 'Check: $1'], [/^มีปัญหา: (.*)$/, 'Problem: $1'],
    [/^ดิสก์ใช้ (\d+)%$/, 'Disk $1% used'],
    [/^\(ว่าง (\d+) GB\)$/, '($1 GB free)'],
    [/^กล้อง (\d+)\/(\d+) ออนไลน์$/, 'Cameras $1/$2 online'],
    [/^· ดิสก์ใช้ (\d+)% \(ว่าง (\d+) GB\)$/, '· Disk $1% used ($2 GB free)'],
    [/^(.*)\/วัน$/, '$1/day'],
    [/^ดูได้ที่เซิร์ฟเวอร์พื้นที่นั้น: แท็บ "พื้นที่" → กุญแจเชื่อมต่อ หรือคำสั่ง hub-token$/, 'Find it on that server: Sites tab → Connection key, or the hub-token command'],
    [/^กล้อง 1 ตัว · ออนไลน์ (\d+)$/, '1 camera · $1 online'],
    [/^พบกล้องใหม่ 1 ตัวในเครือข่าย$/, '1 new camera found on the network'],
    [/^โหมดสี: (\S+)(?: \(กดเพื่อเปลี่ยน\))?$/, 'Colour mode: $1'],
    [/^กล้อง (\d+)$/, 'Camera $1'],
    [/^(.*) \((\d+)%\) · วิดีโอ (.*)$/, '$1 ($2%) · video $3'],
    [/^ด้านล่าง หน้าจอ (.*) ของกล้องจะเปิดขึ้น$/, 'below. The $1 screen will open'],
    [/^กล้อง (\d+) ตัว · ออนไลน์ (\d+)$/, '$1 cameras · $2 online'],
    [/^พื้นที่: (.*)$/, 'Site: $1'],
    [/^มีภาพบันทึก (?:(\d+) ชม\. )?(\d+) นาที — .*$/, (_, h, m) => `${h ? h + ' h ' : ''}${m} min recorded — click the time bar to choose what to watch`],
    [/^เริ่มเวลา \((.*)\)$/, 'Start time ($1)'],
    [/^(\d+) นาที$/, '$1 min'], [/^(\d+) ชั่วโมง$/, '$1 h'], [/^· (\d+) ช่อง$/, '· $1 ch'],
    [/^โมเดล AI: (.*)$/, 'AI model: $1'], [/^· เฉลี่ย (\d+) มิลลิวินาที\/ภาพ$/, '· avg $1 ms per frame'],
    [/^AI ทำงานไม่ได้: (.*)$/, 'AI cannot run: $1'],
    [/^ใช้ไป$/, 'Used'], [/^\((\d+)%\) · วิดีโอ (.*)$/, '($1%) · video $2'],
    [/^ประมาณ (\d+) วัน$/, 'About $1 days'],
    [/^ประมาณ (\d+) วัน ⚠ น้อยกว่าที่ตั้งไว้ \((\d+) วัน\) ภาพเก่าจะถูกเขียนทับก่อนครบ$/, 'About $1 days ⚠ less than the setting ($2 days) — old footage will be overwritten before then'],
    [/^· ตรวจพบรูปแบบสตรีม(.*)$/, '· stream format detected$1'],
    [/^(.*) ที่ (\S+) ยังไม่ได้ตั้งรหัสผ่าน \(ค่าโรงงาน\) จึงยังดูภาพไม่ได้$/, '$1 at $2 has no password yet (factory default), so it cannot be viewed'],
    [/^กล้อง (.*) ที่$/, 'Camera $1 at'],
    [/^เพิ่มกล้องทั้งหมด \((\d+) ตัว\)$/, 'Add all cameras ($1)'], [/^เพิ่มทั้งหมด \((\d+)\)$/, 'Add all ($1)'],
    [/^เพิ่มสำเร็จ (\d+) ตัว$/, 'Added $1'], [/^เพิ่มสำเร็จ (\d+) ตัว · ไม่สำเร็จ (\d+) ตัว (.*)$/, 'Added $1 · failed $2 $3'],
    [/^พบกล้องใหม่ (\d+) ตัวในเครือข่าย$/, '$1 new cameras found on the network'],
    [/^กำลังดาวน์โหลด (\d+)%$/, 'Downloading $1%'], [/^ทำงานอยู่ ใช้ประมาณ (\d+) วินาทีต่อภาพ$/, 'Running, about $1 seconds per picture'],
    [/^ดาวน์โหลดไม่สำเร็จ ตรวจสอบอินเทอร์เน็ต ระบบจะลองใหม่เอง$/, 'Download failed. Check the internet connection; it will try again by itself.'],
    [/^ดาวน์โหลดไม่สำเร็จ \(HTTP (\d+)\) ระบบจะลองใหม่เอง$/, 'Download failed (HTTP $1). It will try again by itself.'],
    [/^การดาวน์โหลดขาดช่วง ระบบจะโหลดต่อจากเดิมเอง$/, 'The download was interrupted. It will continue by itself.'],
    [/^ไฟล์ที่ดาวน์โหลดไม่ตรงกับต้นฉบับ จึงลบทิ้งแล้ว$/, 'The downloaded file did not match the original, so it was deleted.'],
    [/^พื้นที่ในไดรฟ์ของระบบไม่พอ ต้องว่างอย่างน้อย (\d+) GB$/, 'Not enough space on the system drive. At least $1 GB must be free.'],
    [/^เครื่องนี้ยังไม่มี Microsoft Visual C\+\+ Redistributable .*$/, 'This PC has no Microsoft Visual C++ Redistributable (x64). Get it from the Microsoft website, then turn this on again.'],
    [/^ตัววิเคราะห์ภาพหยุดทำงาน: (.*)$/, 'The AI stopped: $1'], [/^ตัววิเคราะห์ภาพเปิดไม่สำเร็จภายใน 5 นาที$/, 'The AI did not start within 5 minutes'],
    [/^กำลังสแกน(.*)… \(ประมาณ 10 วินาที\)$/, 'Scanning $1… (about 10 seconds)'],
    [/^พบ (\d+) อุปกรณ์ในวง (.+?) — กด "เพิ่ม" แล้วใส่รหัสผ่านกล้อง$/, '$1 devices found in $2 — press "Add" and enter the camera password'],
    [/^ไม่พบกล้องในวง (.+?) — (.*)$/, 'No cameras found in $1 — $2'],
    [/^I-Frame ทุก (\d+) เฟรม$/, 'I-Frame every $1 frames'],
    [/^ภาพสดจะเริ่มช้าได้ถึง (\d+) วินาที — (.*)$/, 'Live view may take up to $1 seconds to start — $2'],
    [/^(.*) · พบผ่าน (.*)$/, '$1 · found via $2'],
    [/^(.*) — เปลี่ยน IP กล้องให้อยู่วงเดียวกับเซิร์ฟเวอร์ก่อน ด้วยโปรแกรม (.*)$/, '$1 — change the camera IP to the server network first using $2'],
    [/^เชื่อมต่อได้ ✓ พบกล้อง (\d+) ตัว$/, 'Connected ✓ $1 cameras found'], [/^ลบ "(.*)" ออกจากระบบ\?$/, 'Remove "$1" from the system?'],
    [/^เลิกเชื่อมต่อ "(.*)"\? \(ข้อมูลบนเซิร์ฟเวอร์พื้นที่นั้นไม่ถูกลบ\)$/, 'Disconnect "$1"? (data on that server is not deleted)'],
    [/^ลบผู้ใช้ "(.*)"\?$/, 'Delete user "$1"?'], [/^✓ เพิ่มแล้ว: (.*)$/, '✓ Added: $1'],
    [/^รหัสผ่านต้องยาวอย่างน้อย (\d+) ตัว$/, 'The password must be at least $1 characters'],
    [/^เปิด AI สดพร้อมกันได้ไม่เกิน (\d+) กล้อง — ปิดกล้องอื่นก่อน$/, 'Live AI can run on at most $1 cameras at once — close another camera first'],
    [/^มีกล้อง (.*) อยู่ในระบบแล้ว$/, 'The camera $1 is already in the system'],
    [/^ปลายทางตอบกลับ (.*)$/, 'The remote server replied $1'], [/^เซิร์ฟเวอร์อัปเดตตอบกลับ (.*)$/, 'The update server replied $1'],
    [/^เช็กอัปเดตไม่สำเร็จ: (.*)$/, 'Could not check for updates: $1'], [/^อัปเดตไม่สำเร็จ: (.*)$/, 'Update failed: $1'], [/^ติดตั้งไม่สำเร็จ: (.*)$/, 'Installation failed: $1'],
    [/^FFmpeg หยุดทำงาน \(code (.*)$/, 'FFmpeg stopped (code $1'], [/^เขียนโฟลเดอร์บันทึก (.*)$/, 'Write to the recording folder $1'],
    [/^เชื่อมต่อ (.*)$/, 'Connection $1'],
    [/^เกิดข้อผิดพลาด \((.*)$/, 'Error ($1'], [/^มีเวอร์ชันใหม่ (.*)$/, 'New version available: $1'],
    [/^ตรวจล่าสุด (.*)$/, 'Last checked $1'], [/^(\d+) วัน$/, '$1 days'],
  ];

  // Long phrases are also replaced inside bigger text (longest first). Short words only match a whole text,
  // so a camera called "พื้นที่ 1" or any other text you typed is left alone.
  const SEG = Object.keys(D).filter(k => (k.match(/[฀-๿]/g) || []).length >= 8).sort((a, b) => b.length - a.length);
  // Last step: translate leftover Thai words/phrases between other characters (digits, symbols), except
  // very common nouns that people also use as names for their own cameras and sites.
  const EXACT_ONLY = new Set(['พื้นที่', 'ผู้ใช้', 'อุปกรณ์', 'ทั้งหมด', 'สัตว์', 'ว่าง', 'ทั่วไป', 'คน', 'ชื่อ', 'รุ่น', 'ยี่ห้อ', 'ประเภท', 'ระบบ', 'ย้อนหลัง', 'ดูสด', 'ตั้งค่า', 'เหตุการณ์']);
  const ok = w => D[w] !== undefined && !EXACT_ONLY.has(w);
  function words(text) {
    return text.replace(/[\u0E00-\u0E7F]+(?: [\u0E00-\u0E7F]+)*/g, run => {
      if (ok(run)) return D[run];
      const w = run.split(' '), res = [];
      for (let i = 0; i < w.length;) {
        let hit = false;
        for (let j = w.length; j > i; j--) { const ph = w.slice(i, j).join(' '); if (ok(ph)) { res.push(D[ph]); i = j; hit = true; break; } }
        if (!hit) res.push(w[i++]);
      }
      return res.join(' ');
    });
  }
  const cache = new Map();

  function tr(s) {
    if (lang !== 'en' || typeof s !== 'string' || !THAI.test(s)) return s;
    if (cache.has(s)) return cache.get(s);
    const lead = s.match(/^\s*/)[0], tail = s.match(/\s*$/)[0], core = s.trim();
    let out = D[core];
    if (out === undefined) {
      for (const [rx, to] of P) if (rx.test(core)) { out = core.replace(rx, to); break; }
      if (out === undefined) out = core;
      if (THAI.test(out)) for (const k of SEG) if (out.includes(k)) out = out.split(k).join(D[k]);
      if (THAI.test(out)) out = words(out);
    }
    const res = lead + out + tail;
    if (cache.size > 3000) cache.clear();
    cache.set(s, res);
    return res;
  }

  const ATTRS = ['placeholder', 'title', 'aria-label', 'alt'];
  function fixNode(n) {
    if (n.nodeType === 3) { const v = n.nodeValue; if (THAI.test(v)) { const t = tr(v); if (t !== v) n.nodeValue = t; } return; }
    if (n.nodeType !== 1) return;
    if (n.tagName === 'SCRIPT' || n.tagName === 'STYLE') return;
    for (const a of ATTRS) { const v = n.getAttribute(a); if (v && THAI.test(v)) { const t = tr(v); if (t !== v) n.setAttribute(a, t); } }
    for (let c = n.firstChild; c; c = c.nextSibling) fixNode(c);
  }

  function start() {
    document.documentElement.lang = 'en';
    const obs = new MutationObserver(list => {
      for (const m of list) {
        if (m.type === 'childList') m.addedNodes.forEach(fixNode);
        else if (m.type === 'characterData') fixNode(m.target);
        else if (m.type === 'attributes') fixNode(m.target);
      }
    });
    obs.observe(document.documentElement, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATTRS });
    fixNode(document.documentElement);
    // native dialogs
    const c = window.confirm.bind(window), a = window.alert.bind(window);
    window.confirm = m => c(tr(m)); window.alert = m => a(tr(m));
  }

  window.i18n = {
    lang, tr,
    set(l) { localStorage.giv_lang = l; location.reload(); },
    locale: lang === 'en' ? 'en-GB' : 'th-TH',
    // used by the static check in tools/check-i18n.js
    _dict: D, _patterns: P,
  };
  if (lang === 'en') { if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start); else start(); }
})();
