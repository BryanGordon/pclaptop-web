import {defineField, defineType} from 'sanity'

export const product = defineType({
  name: 'product',
  title: 'Producto',
  type: 'document',
  fields: [
    defineField({
      name: 'model',
      title: 'Modelo',
      type: 'string',
      validation: (Rule) => Rule.required(),
    }),
    defineField({
      name: 'slug',
      title: 'Slug',
      type: 'slug',
      options: {source: 'model', maxLength: 96},
      validation: (Rule) => Rule.required(),
    }),
    defineField({
      name: 'category',
      title: 'Categoría',
      type: 'reference',
      to: [{type: 'category'}],
      validation: (Rule) => Rule.required(),
    }),
    defineField({
      name: 'price',
      title: 'Precio',
      type: 'price',
      validation: (Rule) => Rule.required(),
    }),
    defineField({
      name: 'specs',
      title: 'Especificaciones',
      type: 'array',
      of: [{type: 'string'}],
      validation: (Rule) => Rule.required().min(1),
    }),
    defineField({
      name: 'image',
      title: 'Imagen',
      type: 'imageWithAlt',
      validation: (Rule) => Rule.required(),
    }),
    defineField({
      name: 'tags',
      title: 'Tags',
      type: 'productTags',
      description: 'Opcional. Los valores deben existir en el vocabulario de filtros.',
    }),
    defineField({
      name: 'createdAt',
      title: 'Creado el',
      type: 'datetime',
      initialValue: () => new Date().toISOString(),
      validation: (Rule) => Rule.required(),
    }),
    defineField({
      name: 'onOffer',
      title: 'En oferta',
      type: 'boolean',
      initialValue: false,
    }),
    defineField({
      name: 'offerPrice',
      title: 'Precio de oferta',
      type: 'price',
      hidden: ({parent}) => !parent?.onOffer,
      validation: (Rule) =>
        Rule.custom((value, context) => {
          const parent = context.parent as {onOffer?: boolean} | undefined
          if (parent?.onOffer && !value) {
            return 'El precio de oferta es obligatorio cuando el producto está en oferta.'
          }
          return true
        }),
    }),
  ],
  preview: {
    select: {title: 'model', subtitle: 'slug.current', media: 'image'},
  },
})
