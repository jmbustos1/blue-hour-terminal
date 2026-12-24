variable "aws_region" {
  type        = string
  default     = "us-east-1"
  description = "Región del bucket de sesiones."
}

variable "aws_profile" {
  type        = string
  default     = null
  description = "Perfil de ~/.aws/config con permisos para crear el bucket y los usuarios. null = el perfil por defecto."
}

variable "proyecto" {
  type        = string
  default     = "blue-hour-terminal"
  description = "Etiqueta Proyecto y prefijo de los nombres."
}

variable "pipeline" {
  type        = string
  default     = "sesiones"
  description = "Etiqueta Pipeline: separa este gasto en la consola de costos."
}

variable "equipos" {
  type        = list(string)
  default     = ["thinkpad", "macbook"]
  description = "Un usuario de IAM y una carpeta del bucket por cada equipo."
}

variable "dias_versiones" {
  type        = number
  default     = 7
  description = "Días que S3 conserva la versión anterior de una sesión después de volver a subirla."
}
