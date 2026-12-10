import {defineField, defineType} from 'sanity'

export const price = defineType({
  name: 'price',
  title: 'Precio',
  type: 'object',
  fields: [
    defineField({
      name: 'amount',
      title: 'Importe',
      type: 'number',
      description: 'Importe en unidades mayores: 1450 significa 1450 USD.',
      validation: (Rule) => Rule.required().min(0),
    }),
    defineField({
      name: 'currency',
      title: 'Moneda',
      type: 'string',
      initialValue: 'USD',
      description: 'Código ISO 4217 de tres letras mayúsculas.',
      validation: (Rule) =>
        Rule.required().regex(/^[A-Z]{3}$/, {name: 'ISO 4217', invert: false}),
    }),
  ],
})
