TRUNCATE TABLE product_embeddings;
ALTER TABLE product_embeddings ALTER COLUMN embedding TYPE vector(512);
