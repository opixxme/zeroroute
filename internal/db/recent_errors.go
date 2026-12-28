package db

// Limit the indexed read before decoding JSON. Keep large payloads out of the
// window sort and omit metadata for malformed or oversized legacy documents.
// A folded match is safe only when one node owns that spelling.
const recentErrorQuery = `WITH recent AS MATERIALIZED (
 SELECT id, timestamp, coalesce(provider,'') provider, coalesce(model,'') model,
        coalesce(connectionId,'') conn,
        CASE WHEN length(CAST(data AS BLOB)) <= 262144 THEN CASE WHEN json_valid(data) THEN
          json_extract(data,'$.connName','$.response.status','$.attempts[#-1].statusCode') END END fields
 FROM requestDetails WHERE timestamp >= ? AND timestamp < ? AND status = 'error'
 ORDER BY timestamp DESC, id DESC LIMIT 100
), parsed AS (
 SELECT *, CAST(coalesce(json_extract(fields,'$[1]'),json_extract(fields,'$[2]')) AS INTEGER) code
 FROM recent
), normalized AS (
 SELECT *, CASE WHEN code BETWEEN 400 AND 599 THEN code ELSE 0 END http FROM parsed
), ranked AS (
 SELECT *, count(*) OVER g total,
 row_number() OVER (g ORDER BY timestamp DESC, id DESC) ordinal
 FROM normalized WINDOW g AS (PARTITION BY provider, conn, model, http)
), latest AS MATERIALIZED (
 SELECT * FROM ranked WHERE ordinal=1 ORDER BY timestamp DESC, id DESC LIMIT 5
), folded AS (
 SELECT id, name FROM providerNodes WHERE id COLLATE NOCASE IN (SELECT provider FROM latest)
 GROUP BY id COLLATE NOCASE HAVING count(*)=1
)
SELECT l.id,l.timestamp,l.provider,l.model,coalesce(n.id,f.id,''),coalesce(n.name,f.name,''),
 substr(coalesce(nullif(trim(c.name),''),CASE WHEN json_type(l.fields,'$[0]')='text'
 THEN json_extract(l.fields,'$[0]') END,''),1,120),l.http,l.total,
 CASE WHEN c.isActive=1 AND c.id<>'' AND c.provider=l.provider THEN c.id ELSE '' END,
 l.conn<>'' AND l.provider<>'' AND l.model<>'',
 CASE WHEN l.conn<>'' AND l.provider<>'' AND l.model<>'' THEN coalesce((
   SELECT CASE WHEN d.status='success' THEN d.timestamp ELSE '' END
   FROM requestDetails d WHERE d.connectionId=l.conn AND d.provider=l.provider AND d.model=l.model
     AND d.timestamp>l.timestamp AND d.timestamp<?2 AND d.status IN ('success','error')
   ORDER BY d.timestamp DESC,d.status ASC LIMIT 1
 ),'') ELSE '' END
FROM latest l LEFT JOIN providerConnections c ON c.id=l.conn AND c.provider=l.provider COLLATE NOCASE
LEFT JOIN providerNodes n ON n.id=coalesce(c.provider,l.provider)
LEFT JOIN folded f ON n.id IS NULL AND f.id=l.provider COLLATE NOCASE
ORDER BY l.timestamp DESC,l.id DESC`
