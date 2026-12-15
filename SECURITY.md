# Política de seguridad

Supay maneja certificados digitales (.p12), credenciales SIAT y datos fiscales. Tomamos en serio cualquier reporte de seguridad.

## Cómo reportar una vulnerabilidad

**No abra un issue público.** Use el reporte privado de GitHub:

1. Vaya a la pestaña **Security** del repositorio.
2. Pulse **Report a vulnerability** (GitHub Private Vulnerability Reporting).
3. Describa el problema, los pasos para reproducirlo y su impacto.

Incluya, si es posible: versión o commit, configuración relevante (sin secretos reales) y una prueba de concepto mínima.

Intentamos responder en **5 días hábiles** y mantenerle informado hasta publicar la corrección. Le daremos crédito si lo desea.

## Alcance

Nos interesan especialmente:

- Fuga de datos entre empresas (aislamiento multi-tenant, `X-Company-ID`, API keys).
- Exposición o descifrado de certificados `.p12`, contraseñas, tokens SIAT o `ENCRYPTION_KEY`.
- Evasión de autenticación o autorización (API keys, JWT, descargas firmadas de `/storage/download`).
- Inyección (SQL, XML/XXE, SSRF) en la API o en el adaptador SIAT.
- Emisión, anulación o alteración de facturas sin autorización.

Fuera de alcance: ataques que requieran acceso previo al servidor o a la base de datos, denegación de servicio por volumen, y fallas de servicios de terceros (SIAT, Cloudflare R2, proveedores de correo).

## Buenas prácticas al desplegar

- Genere `ENCRYPTION_KEY`, `JWT_SECRET` y `STORAGE_SIGNING_SECRET` con `openssl rand -base64 48` y no los reutilice entre entornos.
- Nunca versione `backend/.env`, certificados ni el directorio `storage/`.
- Mantenga el bucket R2 privado y no registre URLs prefirmadas en logs.
- Respalde `./storage` junto con PostgreSQL: sin los archivos, los certificados cifrados dejan de ser legibles.
- Publique la API detrás de TLS; el compose enlaza a `127.0.0.1` por defecto.

## Versiones soportadas

Solo se corrige la rama `main`.
