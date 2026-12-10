-- Removes only the demo rows, and only while nothing was booked on them.
DELETE FROM masters m
WHERE m.name IN ('Мария', 'Елена')
  AND NOT EXISTS (SELECT 1 FROM bookings b WHERE b.master_id = m.id);

DELETE FROM services s
WHERE s.name IN ('Дамско подстригване', 'Мъжко подстригване', 'Боядисване', 'Сешоар и прическа',
                 'Класически маникюр', 'Маникюр с гел лак', 'Педикюр', 'Дизайн на нокът')
  AND NOT EXISTS (SELECT 1 FROM bookings b WHERE b.service_id = s.id);
