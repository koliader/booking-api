-- Demo data: the services of the salon-demo price list
-- (salon-demo/src/data/services.ts) and two fictional masters.
INSERT INTO services (name, duration_min, price_cents, price_from) VALUES
    ('Дамско подстригване', 45, 1800, false),
    ('Мъжко подстригване', 30, 1000, false),
    ('Боядисване', 90, 3100, true),
    ('Сешоар и прическа', 30, 1300, false),
    ('Класически маникюр', 45, 1500, false),
    ('Маникюр с гел лак', 60, 2000, false),
    ('Педикюр', 60, 2300, false),
    ('Дизайн на нокът', 15, 300, true);

INSERT INTO masters (name) VALUES ('Мария'), ('Елена');

INSERT INTO master_services (master_id, service_id)
SELECT m.id, s.id
FROM masters m
JOIN services s ON
    (m.name = 'Мария' AND s.name IN ('Дамско подстригване', 'Мъжко подстригване', 'Боядисване', 'Сешоар и прическа'))
 OR (m.name = 'Елена' AND s.name IN ('Класически маникюр', 'Маникюр с гел лак', 'Педикюр', 'Дизайн на нокът'));
