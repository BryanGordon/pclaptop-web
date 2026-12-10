import {defineField, defineType} from 'sanity'

export const imageWithAlt = defineType({
  name: 'imageWithAlt',
  title: 'Imagen',
  type: 'image',
  options: {hotspot: true},
  fields: [
    defineField({
      name: 'alt',
      title: 'Texto alternativo',
      type: 'string',
      description: 'Describe la imagen para accesibilidad y SEO.',
      validation: (Rule) =>
        Rule.custom((value, context) => {
          const parent = context.parent as {asset?: {_ref?: string}} | undefined
          if (parent?.asset && !value) {
            return 'El texto alternativo es obligatorio cuando hay una imagen.'
          }
          return true
        }),
    }),
  ],
})
